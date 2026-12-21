// Comando servidor sobe o servico de videos: le a configuracao, conecta ao banco, ao
// armazenamento e ao RabbitMQ, e roda juntos a API HTTP, os consumidores de eventos e o
// publicador da outbox ate receber o sinal de parada.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/execucao"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/migracoes"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/respostahttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/servidorhttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/tokenacesso"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/adaptadores/apihttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/adaptadores/mensageriaeventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/adaptadores/repositoriopostgres"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/infraestrutura"
	migracoesvideos "github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/migracoes"
)

const (
	nomeTravaMigracoes = "migracoes-videos"
	// O tempo de leitura cobre o envio inteiro de um video de 500 MB, mesmo numa rede lenta; o de
	// escrita conta a partir do cabecalho, por isso precisa cobrir o envio tambem.
	tempoMaximoLeitura      = 10 * time.Minute
	tempoMaximoEscrita      = 10 * time.Minute
	tempoMaximoEncerramento = 15 * time.Second
)

func main() {
	registrador := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("servico", "videos")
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
	banco, erro := migracoes.AbrirBancoMigrado(contexto, configuracao.Banco, nomeTravaMigracoes, migracoesvideos.Arquivos)
	if erro != nil {
		return erro
	}
	defer func() { erroFinal = errors.Join(erroFinal, banco.Close()) }()

	armazenamentoObjetos, erro := armazenamento.Conectar(contexto, configuracao.Armazenamento)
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

	registrador.Info("servico pronto", "porta", configuracao.PortaHttp)
	erro = execucao.ExecutarJuntas(contexto, montarTarefas(banco, armazenamentoObjetos, conexao, publicador, configuracao, registrador)...)
	if erro != nil {
		return erro
	}
	registrador.Info("servico encerrado")
	return nil
}

func montarTarefas(banco *sql.DB, armazenamentoObjetos *armazenamento.Armazenamento, conexao *mensageria.Conexao, publicador *mensageria.Publicador, configuracao infraestrutura.Configuracao, registrador *slog.Logger) []execucao.Tarefa {
	repositorioVideos := repositoriopostgres.NovoRepositorioVideosPostgres(banco)
	tratadorEventos := mensageriaeventos.NovoTratadorEventos(casosdeuso.NovoAtualizarStatusVideo(repositorioVideos, time.Now), registrador)
	publicarPendentes := casosdeuso.NovoPublicarEventosPendentes(
		repositoriopostgres.NovoRepositorioOutboxPostgres(banco), mensageriaeventos.NovoPublicadorEventos(publicador), configuracao.TamanhoLoteOutbox)
	servidor := montarServidor(banco, repositorioVideos, armazenamentoObjetos, configuracao, registrador)

	return []execucao.Tarefa{
		func(contexto context.Context) error {
			return servidorhttp.ExecutarAteEncerramento(contexto, servidor, tempoMaximoEncerramento)
		},
		func(contexto context.Context) error {
			return conexao.Consumir(contexto, mensageriaeventos.FilaEventosStatus, configuracao.CreditosConsumo, tratadorEventos.TratarEventoStatus)
		},
		func(contexto context.Context) error {
			return conexao.Consumir(contexto, mensageriaeventos.FilaMensagensMortas, configuracao.CreditosConsumo, tratadorEventos.TratarMensagemMorta)
		},
		execucao.RepetirPeriodicamente(configuracao.IntervaloPublicacaoOutbox, func(contexto context.Context) {
			// Um evento nao publicado fica pendente na outbox e e tentado de novo no proximo ciclo.
			if _, erro := publicarPendentes.Executar(contexto); erro != nil && contexto.Err() == nil {
				registrador.Warn("falha ao publicar eventos da outbox", "erro", erro)
			}
		}),
		conexao.AguardarPerdaDefinitiva,
	}
}

func montarServidor(banco *sql.DB, repositorioVideos *repositoriopostgres.RepositorioVideosPostgres, armazenamentoObjetos *armazenamento.Armazenamento, configuracao infraestrutura.Configuracao, registrador *slog.Logger) *http.Server {
	api := apihttp.NovaApiVideos(
		casosdeuso.NovoReceberVideo(repositorioVideos, armazenamentoObjetos, configuracao.TamanhoMaximoVideoBytes, time.Now),
		casosdeuso.NovoListarVideos(repositorioVideos),
		tokenacesso.NovoValidador(configuracao.ChavePublicaToken, time.Now),
		banco,
		respostahttp.NovoEscritor(registrador),
		apihttp.Configuracao{
			TamanhoMaximoVideoBytes: configuracao.TamanhoMaximoVideoBytes,
			MaximoEnviosSimultaneos: configuracao.MaximoEnviosSimultaneos,
			PrazoRetencao:           configuracao.PrazoRetencao,
		},
	)
	return servidorhttp.NovoServidor(servidorhttp.Configuracao{
		Endereco:           net.JoinHostPort("", configuracao.PortaHttp),
		TempoMaximoLeitura: tempoMaximoLeitura,
		TempoMaximoEscrita: tempoMaximoEscrita,
	}, api.Rotas(registrador), registrador)
}
