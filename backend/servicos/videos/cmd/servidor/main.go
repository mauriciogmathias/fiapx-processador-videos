// Comando servidor sobe o servico de videos: le a configuracao, conecta ao banco, ao
// armazenamento e ao RabbitMQ, e roda juntos a API HTTP, os consumidores de eventos, o
// publicador da outbox e a limpeza periodica ate receber o sinal de parada. O Redis e so cache:
// o servico sobe e funciona sem ele.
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

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/execucao"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/migracoes"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/respostahttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/servidorhttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/tokenacesso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/adaptadores/apihttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/adaptadores/armazenamentoobjetos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/adaptadores/cachelistagem"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/adaptadores/linkdownload"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/adaptadores/mensageriaeventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/adaptadores/repositoriopostgres"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/infraestrutura"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/infraestrutura/clienteredis"
	migracoesvideos "github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/migracoes"
)

const (
	nomeServico        = "videos"
	nomeTravaMigracoes = "migracoes-videos"
	nomeTravaRetencao  = "retencao-videos"
	// Fixadas pelos contratos: link valido por 5 min (docs/api-videos.yaml) e listagem no cache
	// por 60 s (docs/banco-de-dados.md).
	validadeLinkDownload  = 5 * time.Minute
	validadeCacheListagem = 60 * time.Second
	// O tempo de leitura cobre o envio inteiro de um video de 500 MB numa rede de cerca de
	// 2,3 Mbit/s; o de escrita conta a partir do cabecalho, por isso precisa cobrir o envio
	// tambem, alem do download do zip. Ficam abaixo da margem dos objetos orfaos (1 h).
	tempoMaximoLeitura      = 30 * time.Minute
	tempoMaximoEscrita      = 30 * time.Minute
	tempoMaximoEncerramento = 15 * time.Second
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
	banco, erro := migracoes.AbrirBancoMigrado(contexto, configuracao.Banco, nomeTravaMigracoes, migracoesvideos.Arquivos)
	if erro != nil {
		return erro
	}
	defer func() { erroFinal = errors.Join(erroFinal, banco.Close()) }()

	armazenamentoCompartilhado, erro := armazenamento.Conectar(contexto, configuracao.Armazenamento)
	if erro != nil {
		return erro
	}
	cache := clienteredis.NovoCliente(configuracao.Redis)
	defer func() { erroFinal = errors.Join(erroFinal, cache.Fechar()) }()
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
	dependencias := dependenciasServico{
		banco:         banco,
		armazenamento: armazenamentoobjetos.NovoArmazenamentoObjetos(armazenamentoCompartilhado),
		cache:         cache,
		conexao:       conexao,
		publicador:    publicador,
	}
	erro = execucao.ExecutarJuntas(contexto, montarTarefas(dependencias, configuracao, registrador)...)
	if erro != nil {
		return erro
	}
	registrador.Info("servico encerrado")
	return nil
}

// dependenciasServico reune as conexoes abertas na subida, compartilhadas pelas tarefas.
type dependenciasServico struct {
	banco         *sql.DB
	armazenamento *armazenamentoobjetos.ArmazenamentoObjetos
	cache         *clienteredis.Cliente
	conexao       *mensageria.Conexao
	publicador    *mensageria.Publicador
}

func montarTarefas(dependencias dependenciasServico, configuracao infraestrutura.Configuracao, registrador *slog.Logger) []execucao.Tarefa {
	banco, conexao := dependencias.banco, dependencias.conexao
	// Toda gravacao passa pelo cache, que invalida a listagem do dono; a retencao tambem.
	repositorioVideos := cachelistagem.NovoRepositorioComCache(
		repositoriopostgres.NovoRepositorioVideosPostgres(banco), dependencias.cache, validadeCacheListagem, registrador)
	tratadorEventos := mensageriaeventos.NovoTratadorEventos(
		casosdeuso.NovoAtualizarStatusVideo(repositorioVideos, dependencias.armazenamento, configuracao.PrazoRetencao, time.Now), registrador)
	publicarPendentes := casosdeuso.NovoPublicarEventosPendentes(
		repositoriopostgres.NovoRepositorioOutboxPostgres(banco), mensageriaeventos.NovoPublicadorEventos(dependencias.publicador, registrador), configuracao.TamanhoLoteOutbox)
	aplicarRetencao := casosdeuso.NovoAplicarRetencao(
		repositoriopostgres.NovaTravaExclusivaPostgres(banco, nomeTravaRetencao), repositoriopostgres.NovasConsultasRetencaoPostgres(banco),
		repositorioVideos, dependencias.armazenamento, casosdeuso.ConfiguracaoRetencao{
			Prazo:               configuracao.PrazoRetencao,
			MargemObjetosOrfaos: configuracao.MargemObjetosOrfaos,
			TamanhoLote:         configuracao.TamanhoLoteRetencao,
		}, time.Now)
	servidor := montarServidor(banco, repositorioVideos, dependencias.armazenamento, configuracao, registrador)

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
			if _, erro := publicarPendentes.Executar(contexto); erro != nil && contexto.Err() == nil && !errors.Is(erro, mensageriaeventos.ErroEventoNaoPublicado) {
				registrador.Warn("falha ao publicar eventos da outbox", "erro", erro)
			}
		}),
		execucao.RepetirPeriodicamente(configuracao.IntervaloRetencao, func(contexto context.Context) {
			registrarCicloRetencao(contexto, aplicarRetencao, registrador)
		}),
		conexao.AguardarPerdaDefinitiva,
	}
}

// registrarCicloRetencao so registra o ciclo que apagou algo ou falhou: o que falhou e tentado
// de novo no proximo ciclo.
func registrarCicloRetencao(contexto context.Context, aplicarRetencao *casosdeuso.AplicarRetencao, registrador *slog.Logger) {
	resultado, erro := aplicarRetencao.Executar(contexto)
	if erro != nil && contexto.Err() == nil {
		registrador.Warn("falha na limpeza periodica; sera tentada de novo no proximo ciclo", "erro", erro)
	}
	if resultado.ArquivosExpirados+resultado.OriginaisApagados+resultado.ObjetosOrfaosApagados > 0 || resultado.EventosOutboxApagados > 0 {
		registrador.Info("limpeza periodica concluida",
			"arquivosExpirados", resultado.ArquivosExpirados,
			"originaisApagados", resultado.OriginaisApagados,
			"objetosOrfaosApagados", resultado.ObjetosOrfaosApagados,
			"eventosOutboxApagados", resultado.EventosOutboxApagados)
	}
}

func montarServidor(banco *sql.DB, repositorioVideos casosdeuso.RepositorioVideos, armazenamentoObjetos casosdeuso.ArmazenamentoObjetos, configuracao infraestrutura.Configuracao, registrador *slog.Logger) *http.Server {
	registroMetricas := metricas.NovoRegistro()
	repositoriopostgres.RegistrarMetricas(registroMetricas, banco)
	assinador := linkdownload.NovoAssinadorHmac(configuracao.ChaveLinkDownload)
	api := apihttp.NovaApiVideos(
		apihttp.CasosDeUso{
			ReceberVideo:      casosdeuso.NovoReceberVideo(repositorioVideos, armazenamentoObjetos, configuracao.TamanhoMaximoVideoBytes, time.Now),
			ListarVideos:      casosdeuso.NovoListarVideos(repositorioVideos),
			GerarLinkDownload: casosdeuso.NovoGerarLinkDownload(repositorioVideos, assinador, validadeLinkDownload, time.Now),
			BaixarArquivo:     casosdeuso.NovoBaixarArquivo(repositorioVideos, armazenamentoObjetos, assinador, time.Now),
		},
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
	}, api.Rotas(registroMetricas, registrador), registrador)
}
