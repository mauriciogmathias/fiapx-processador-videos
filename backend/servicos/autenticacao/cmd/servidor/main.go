// Comando servidor sobe o servico de autenticacao: le a configuracao, conecta ao banco, aplica
// as migracoes, monta os casos de uso e atende HTTP ate receber o sinal de parada.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/migracoes"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/respostahttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/servidorhttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/tokenacesso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/adaptadores/apihttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/adaptadores/emissortoken"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/adaptadores/hashsenha"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/adaptadores/publicadorlinksenha"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/adaptadores/repositoriopostgres"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/infraestrutura"
	migracoesautenticacao "github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/migracoes"
)

const (
	nomeServico             = "autenticacao"
	nomeTravaMigracoes      = "migracoes-autenticacao"
	tempoMaximoLeitura      = 10 * time.Second
	tempoMaximoEscrita      = 10 * time.Second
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
	banco, erro := migracoes.AbrirBancoMigrado(contexto, configuracao.Banco, nomeTravaMigracoes, migracoesautenticacao.Arquivos)
	if erro != nil {
		return erro
	}
	defer func() { erroFinal = errors.Join(erroFinal, banco.Close()) }()

	api, erro := montarApi(banco, configuracao, registrador)
	if erro != nil {
		return erro
	}
	servidor := servidorhttp.NovoServidor(servidorhttp.Configuracao{
		Endereco:           net.JoinHostPort("", configuracao.PortaHttp),
		TempoMaximoLeitura: tempoMaximoLeitura,
		TempoMaximoEscrita: tempoMaximoEscrita,
	}, api.Rotas(metricas.NovoRegistro(), registrador), registrador)

	registrador.Info("servico pronto", "porta", configuracao.PortaHttp)
	if erro := servidorhttp.ExecutarAteEncerramento(contexto, servidor, tempoMaximoEncerramento); erro != nil {
		return erro
	}
	registrador.Info("servico encerrado")
	return nil
}

func montarApi(banco *sql.DB, configuracao infraestrutura.Configuracao, registrador *slog.Logger) (*apihttp.ApiAutenticacao, error) {
	repositorioUsuarios := repositoriopostgres.NovoRepositorioUsuariosPostgres(banco)
	servicoSenhas := hashsenha.NovoServicoSenhasPbkdf2(hashsenha.IteracoesRecomendadas)
	emissorToken := emissortoken.NovoEmissorTokenJwt(tokenacesso.NovoEmissor(configuracao.ChavePrivadaToken, configuracao.ValidadeToken, time.Now))

	cadastrarUsuario := casosdeuso.NovoCadastrarUsuario(repositorioUsuarios, servicoSenhas, emissorToken, time.Now)
	autenticarUsuario, erro := casosdeuso.NovoAutenticarUsuario(repositorioUsuarios, servicoSenhas, emissorToken)
	if erro != nil {
		return nil, fmt.Errorf("montar o login: %w", erro)
	}
	repositorioRecuperacoes := repositoriopostgres.NovoRepositorioRecuperacoesSenhaPostgres(banco)
	publicadorLinkSenha := publicadorlinksenha.NovoPublicadorLinkSenha(
		mensageria.NovoPublicadorAvulso(mensageria.MontarUrlConexao(configuracao.Mensageria), mensageria.ExchangeEventos, registrador),
		configuracao.EnderecoPublico, time.Now)
	return apihttp.NovaApiAutenticacao(apihttp.CasosDeUso{
		CadastrarUsuario:      cadastrarUsuario,
		AutenticarUsuario:     autenticarUsuario,
		PedirRecuperacaoSenha: casosdeuso.NovoPedirRecuperacaoSenha(repositorioUsuarios, repositorioRecuperacoes, publicadorLinkSenha, configuracao.ValidadeLinkSenha, time.Now),
		RedefinirSenha:        casosdeuso.NovoRedefinirSenha(repositorioRecuperacoes, servicoSenhas, time.Now),
	}, banco, respostahttp.NovoEscritor(registrador)), nil
}
