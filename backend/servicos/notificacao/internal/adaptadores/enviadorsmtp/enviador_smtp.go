// Package enviadorsmtp envia os e-mails por SMTP com a biblioteca padrao: o Mailpit na
// demonstracao, ou um servidor real, sempre com STARTTLS.
package enviadorsmtp

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/dominio"
)

const (
	extensaoStartTls = "STARTTLS"
	// O net/smtp ja se apresenta com este nome por padrao.
	nomeApresentado = "localhost"
)

// Configuracao aceita Usuario e Senha vazios, para servidores sem autenticacao como o Mailpit.
type Configuracao struct {
	// Endereco no formato host:porta.
	Endereco string
	// EnderecoSemTls e o unico endereco que pode receber e-mails sem TLS. A excecao vale para um
	// endereco, e nao para qualquer servidor, para o TLS voltar a ser exigido quando ele muda.
	EnderecoSemTls string
	Usuario        string
	Senha          string
	Remetente      mail.Address
	TempoMaximo    time.Duration
}

type EnviadorSmtp struct {
	configuracao Configuracao
	host         string
	registrador  *slog.Logger
	obterAgora   func() time.Time
	// certificadosConfiaveis fica vazio em producao, para valer a lista do sistema.
	certificadosConfiaveis *x509.CertPool
}

func NovoEnviadorSmtp(configuracao Configuracao, registrador *slog.Logger, obterAgora func() time.Time) (*EnviadorSmtp, error) {
	host, _, erro := net.SplitHostPort(configuracao.Endereco)
	if erro != nil {
		return nil, fmt.Errorf("endereco do servidor SMTP: %w", erro)
	}
	return &EnviadorSmtp{configuracao: configuracao, host: host, registrador: registrador, obterAgora: obterAgora}, nil
}

// Enviar so devolve nil depois de o servidor SMTP aceitar a mensagem.
func (enviador *EnviadorSmtp) Enviar(contexto context.Context, email dominio.Email) (erroFinal error) {
	contexto, trecho := rastreamento.IniciarTrecho(contexto, rastreamento.Interno, "enviar o e-mail pelo SMTP", nil)
	defer func() { trecho.Encerrar(erroFinal != nil, nil) }()
	mensagem, erro := montarMensagem(enviador.configuracao.Remetente, email, enviador.obterAgora())
	if erro != nil {
		return erro
	}
	cliente, erro := enviador.conectar(contexto)
	if erro != nil {
		return erro
	}
	if erro := enviador.entregar(cliente, email.Destinatario, mensagem); erro != nil {
		return errors.Join(erro, cliente.Close())
	}
	// O e-mail ja foi aceito: um erro na despedida nao pode provocar um segundo envio.
	if erro := cliente.Quit(); erro != nil {
		enviador.registrador.WarnContext(contexto, "falha ao encerrar a conversa com o servidor SMTP; o e-mail ja foi aceito", "erro", errors.Join(erro, cliente.Close()))
	}
	return nil
}

// conectar usa um prazo na conexao inteira, porque o net/smtp nao recebe contexto: sem ele, um
// servidor que aceita a conexao e nao responde prenderia o servico. Vale o que vencer primeiro: o
// tempo maximo do SMTP ou o prazo do contexto.
func (enviador *EnviadorSmtp) conectar(contexto context.Context) (*smtp.Client, error) {
	prazo := time.Now().Add(enviador.configuracao.TempoMaximo)
	if prazoContexto, definido := contexto.Deadline(); definido && prazoContexto.Before(prazo) {
		prazo = prazoContexto
	}
	conector := net.Dialer{Deadline: prazo}
	conexao, erro := conector.DialContext(contexto, "tcp", enviador.configuracao.Endereco)
	if erro != nil {
		return nil, fmt.Errorf("conectar ao servidor SMTP: %w", erro)
	}
	if erro := conexao.SetDeadline(prazo); erro != nil {
		return nil, fmt.Errorf("definir o prazo da conexao SMTP: %w", errors.Join(erro, conexao.Close()))
	}
	// Em caso de erro, o NewClient ja fecha a conexao.
	cliente, erro := smtp.NewClient(conexao, enviador.host) // NOSONAR: o STARTTLS comeca numa conexao aberta, e o protegerComTls o exige antes do e-mail
	if erro != nil {
		return nil, fmt.Errorf("iniciar a conversa com o servidor SMTP: %w", erro)
	}
	return cliente, nil
}

func (enviador *EnviadorSmtp) entregar(cliente *smtp.Client, destinatario string, mensagem []byte) error {
	if erro := enviador.protegerEAutenticar(cliente); erro != nil {
		return erro
	}
	if erro := cliente.Mail(enviador.configuracao.Remetente.Address); erro != nil {
		return fmt.Errorf("informar o remetente ao servidor SMTP: %w", erro)
	}
	if erro := cliente.Rcpt(destinatario); erro != nil {
		return fmt.Errorf("informar o destinatario ao servidor SMTP: %w", ocultarTextoRecusa(erro))
	}
	escritorMensagem, erro := cliente.Data()
	if erro != nil {
		return fmt.Errorf("iniciar o envio do e-mail: %w", ocultarTextoRecusa(erro))
	}
	if _, erro := escritorMensagem.Write(mensagem); erro != nil {
		return fmt.Errorf("enviar o e-mail: %w", erro)
	}
	if erro := escritorMensagem.Close(); erro != nil {
		return fmt.Errorf("confirmar o envio do e-mail: %w", ocultarTextoRecusa(erro))
	}
	return nil
}

// ocultarTextoRecusa mantem so o codigo da recusa: depois que o servidor conhece o destinatario, o
// texto dele costuma repetir o endereco, que nao pode ir para o log.
func ocultarTextoRecusa(erro error) error {
	var recusa *textproto.Error
	if errors.As(erro, &recusa) {
		return fmt.Errorf("recusado pelo servidor com o codigo %d", recusa.Code)
	}
	return erro
}

func (enviador *EnviadorSmtp) protegerEAutenticar(cliente *smtp.Client) error {
	// Sem o Hello explicito, o Extension esconderia a recusa e o log culparia a falta de TLS.
	if erro := cliente.Hello(nomeApresentado); erro != nil {
		return fmt.Errorf("apresentar-se ao servidor SMTP: %w", erro)
	}
	if erro := enviador.protegerComTls(cliente); erro != nil {
		return erro
	}
	if enviador.configuracao.Usuario == "" {
		return nil
	}
	autenticacao := smtp.PlainAuth("", enviador.configuracao.Usuario, enviador.configuracao.Senha, enviador.host)
	if erro := cliente.Auth(autenticacao); erro != nil {
		return fmt.Errorf("autenticar no servidor SMTP: %w", erro)
	}
	return nil
}

// protegerComTls desiste se o servidor nao oferece TLS: os e-mails levam o link de senha nova, que
// serve a quem o interceptar (ADR 0016).
func (enviador *EnviadorSmtp) protegerComTls(cliente *smtp.Client) error {
	if ofereceTls, _ := cliente.Extension(extensaoStartTls); !ofereceTls {
		if enviador.configuracao.Endereco == enviador.configuracao.EnderecoSemTls {
			return nil
		}
		return errors.New("o servidor SMTP nao oferece TLS (STARTTLS), e o e-mail nao foi enviado")
	}
	configuracaoTls := &tls.Config{ServerName: enviador.host, RootCAs: enviador.certificadosConfiaveis}
	if erro := cliente.StartTLS(configuracaoTls); erro != nil {
		return fmt.Errorf("proteger a conexao SMTP com TLS: %w", erro)
	}
	return nil
}
