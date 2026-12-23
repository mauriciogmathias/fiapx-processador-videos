// Comando notificacao consome os pedidos de e-mail e os envia: aviso do video que terminou em
// CONCLUIDO ou ERRO (RF08, RL10, RL19) e link de senha nova (RL20), ate receber o sinal de parada.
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

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/execucao"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/migracoes"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/respostahttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/servidorhttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/adaptadores/enviadorsmtp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/adaptadores/mensageriaeventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/adaptadores/registropostgres"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/infraestrutura"
	migracoesnotificacao "github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/migracoes"
)

const (
	nomeTravaMigracoes      = "migracoes-notificacao"
	tempoMaximoLeitura      = 10 * time.Second
	tempoMaximoEscrita      = 10 * time.Second
	tempoMaximoEncerramento = 15 * time.Second
)

func main() {
	registrador := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("servico", "notificacao")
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
	enviador, erro := enviadorsmtp.NovoEnviadorSmtp(configuracao.Smtp, registrador, time.Now)
	if erro != nil {
		return erro
	}
	banco, erro := migracoes.AbrirBancoMigrado(contexto, configuracao.Banco, nomeTravaMigracoes, migracoesnotificacao.Arquivos)
	if erro != nil {
		return erro
	}
	defer func() { erroFinal = errors.Join(erroFinal, banco.Close()) }()
	conexao, erro := mensageria.Conectar(contexto, mensageria.MontarUrlConexao(configuracao.Mensageria), registrador)
	if erro != nil {
		return erro
	}
	defer func() { erroFinal = errors.Join(erroFinal, conexao.Fechar(context.WithoutCancel(contexto))) }()

	enviarNotificacao := casosdeuso.NovoEnviarNotificacao(registropostgres.NovoRegistroNotificacoesPostgres(banco), enviador, time.Now)
	tratador := mensageriaeventos.NovoTratadorPedidosNotificacao(enviarNotificacao, configuracao.EnderecoPublico, registrador)
	servidor := montarServidorSaude(banco, configuracao.PortaHttp, registrador)
	registrador.Info("servico pronto", "porta", configuracao.PortaHttp)
	erro = execucao.ExecutarJuntas(contexto,
		func(contexto context.Context) error {
			return conexao.Consumir(contexto, mensageriaeventos.FilaPedidosNotificacao, mensageriaeventos.CreditosConsumo, tratador.Tratar)
		},
		func(contexto context.Context) error {
			return servidorhttp.ExecutarAteEncerramento(contexto, servidor, tempoMaximoEncerramento)
		},
		conexao.AguardarPerdaDefinitiva,
	)
	if erro != nil {
		return erro
	}
	registrador.Info("servico encerrado")
	return nil
}

// montarServidorSaude atende so GET /saude, na rede interna; o servico nao tem API.
func montarServidorSaude(banco *sql.DB, portaHttp string, registrador *slog.Logger) *http.Server {
	roteador := http.NewServeMux()
	roteador.Handle("GET /saude", servidorhttp.NovoManipuladorSaude(banco, respostahttp.NovoEscritor(registrador)))
	return servidorhttp.NovoServidor(servidorhttp.Configuracao{
		Endereco:           net.JoinHostPort("", portaHttp),
		TempoMaximoLeitura: tempoMaximoLeitura,
		TempoMaximoEscrita: tempoMaximoEscrita,
	}, servidorhttp.RegistrarRequisicoes(registrador, roteador), registrador)
}
