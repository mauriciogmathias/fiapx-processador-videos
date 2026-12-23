// Comando processador consome os videos enviados, extrai os frames com o ffmpeg, grava o zip e
// publica o resultado, um video por vez, ate receber o sinal de parada. Nao tem banco nem estado:
// a escala vem de mais replicas (RF04, RL11).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/execucao"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/servidorhttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/adaptadores/areatrabalho"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/adaptadores/armazenamentoobjetos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/adaptadores/compactacaozip"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/adaptadores/ferramentasvideo"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/adaptadores/mensageriaeventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/dominio"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/infraestrutura"
)

const (
	nomeServico    = "processador"
	comandoFfprobe = "ffprobe"
	comandoFfmpeg  = "ffmpeg"
	// O ffprobe so le os cabecalhos do arquivo local.
	tempoMaximoFfprobe              = 30 * time.Second
	tempoMaximoEncerramentoServidor = 15 * time.Second
)

func main() {
	registrador := slog.New(rastreamento.NovoManipuladorLogs(slog.NewJSONHandler(os.Stdout, nil))).With("servico", nomeServico)
	if erro := executar(registrador); erro != nil {
		registrador.Error("o servico parou com erro", "erro", erro)
		os.Exit(1)
	}
}

func executar(registrador *slog.Logger) (erroFinal error) {
	contexto, pararDeEscutarSinais := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer pararDeEscutarSinais()

	configuracao, erro := infraestrutura.LerConfiguracao()
	if erro != nil {
		return fmt.Errorf("configuracao invalida: %w", erro)
	}
	encerrarRastreamento, erro := rastreamento.Iniciar(contexto, configuracao.EnderecoRastreamento, nomeServico, registrador)
	if erro != nil {
		return erro
	}
	defer encerrarRastreamento()
	if erro := conferirFerramentas(); erro != nil {
		return erro
	}
	areaTrabalho := areatrabalho.NovaAreaTrabalho(configuracao.PastaTrabalho, registrador)
	if erro := areaTrabalho.ApagarSobras(); erro != nil {
		return erro
	}
	armazenamentoCompartilhado, erro := armazenamento.Conectar(contexto, configuracao.Armazenamento)
	if erro != nil {
		return erro
	}
	conexao, erro := mensageria.Conectar(contexto, mensageria.MontarUrlConexao(configuracao.Mensageria), registrador)
	if erro != nil {
		return erro
	}
	defer func() { erroFinal = errors.Join(erroFinal, conexao.Fechar(context.WithoutCancel(contexto))) }()
	publicador, erro := conexao.NovoPublicador(contexto, mensageria.ExchangeEventos)
	if erro != nil {
		return erro
	}
	defer func() { erroFinal = errors.Join(erroFinal, publicador.Fechar(context.WithoutCancel(contexto))) }()

	registroMetricas := metricas.NovoRegistro()
	tratador := montarTratador(armazenamentoCompartilhado, publicador, areaTrabalho, configuracao, registroMetricas, registrador)
	servidorInterno := servidorhttp.NovoServidorInterno(configuracao.PortaHttp, conexao, registroMetricas, registrador)
	registrador.Info("servico pronto", "porta", configuracao.PortaHttp)
	erro = execucao.ExecutarJuntas(contexto,
		func(contexto context.Context) error {
			return conexao.Consumir(contexto, mensageriaeventos.FilaVideosEnviados, mensageriaeventos.CreditosConsumo, tratador.Tratar)
		},
		func(contexto context.Context) error {
			return servidorhttp.ExecutarAteEncerramento(contexto, servidorInterno, tempoMaximoEncerramentoServidor)
		},
		conexao.AguardarPerdaDefinitiva,
	)
	if erro != nil {
		return erro
	}
	registrador.Info("servico encerrado")
	return nil
}

// conferirFerramentas impede o servico de subir sem o ffmpeg: cada video gastaria as tentativas e
// iria para ERRO por um problema da imagem.
func conferirFerramentas() error {
	for _, comando := range []string{comandoFfprobe, comandoFfmpeg} {
		if _, erro := exec.LookPath(comando); erro != nil {
			return fmt.Errorf("ferramenta obrigatoria ausente: %w", erro)
		}
	}
	return nil
}

func montarTratador(armazenamentoCompartilhado *armazenamento.Armazenamento, publicador *mensageria.Publicador, areaTrabalho *areatrabalho.AreaTrabalho, configuracao infraestrutura.Configuracao, registroMetricas *metricas.Registro, registrador *slog.Logger) *mensageriaeventos.TratadorVideosEnviados {
	ferramentas := ferramentasvideo.NovasFerramentasVideo(ferramentasvideo.Configuracao{
		ComandoFfprobe:      comandoFfprobe,
		ComandoFfmpeg:       comandoFfmpeg,
		TempoMaximoAnalise:  tempoMaximoFfprobe,
		TempoMaximoExtracao: configuracao.TempoMaximoFfmpeg,
	})
	processarVideo := casosdeuso.NovoProcessarVideo(casosdeuso.DependenciasProcessamento{
		Armazenamento: armazenamentoobjetos.NovoArmazenamentoObjetos(armazenamentoCompartilhado),
		Analisador:    ferramentas,
		Extrator:      ferramentas,
		Compactador:   compactacaozip.NovoCompactadorZip(registrador),
		AreaTrabalho:  areaTrabalho,
		Publicador:    mensageriaeventos.NovoPublicadorEventos(publicador, time.Now),
	}, dominio.LimitesProcessamento{DuracaoMaxima: configuracao.DuracaoMaximaVideo})
	return mensageriaeventos.NovoTratadorVideosEnviados(processarVideo, mensageriaeventos.NovasMetricasProcessamento(registroMetricas), registrador, time.Now)
}
