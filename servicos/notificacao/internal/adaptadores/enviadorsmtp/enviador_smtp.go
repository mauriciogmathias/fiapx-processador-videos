// Package enviadorsmtp envia a notificacao por SMTP com a biblioteca padrao: o Mailpit na
// demonstracao, ou um servidor real com STARTTLS e autenticacao.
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

	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/notificacao/internal/dominio"
)

const extensaoStartTls = "STARTTLS"

// Configuracao aceita Usuario e Senha vazios, para servidores sem autenticacao como o Mailpit.
type Configuracao struct {
	// Endereco no formato host:porta.
	Endereco    string
	Usuario     string
	Senha       string
	Remetente   mail.Address
	TempoMaximo time.Duration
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
func (enviador *EnviadorSmtp) Enviar(contexto context.Context, notificacao dominio.Notificacao) error {
	mensagem, erro := montarMensagem(enviador.configuracao.Remetente, notificacao, enviador.obterAgora())
	if erro != nil {
		return erro
	}
	cliente, erro := enviador.conectar(contexto)
	if erro != nil {
		return erro
	}
	if erro := enviador.entregar(cliente, notificacao.EmailDestinatario, mensagem); erro != nil {
		return errors.Join(erro, cliente.Close())
	}
	// O e-mail ja foi aceito: um erro na despedida nao pode provocar um segundo envio.
	if erro := cliente.Quit(); erro != nil {
		enviador.registrador.Warn("falha ao encerrar a conversa com o servidor SMTP; o e-mail ja foi aceito", "erro", errors.Join(erro, cliente.Close()))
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
	cliente, erro := smtp.NewClient(conexao, enviador.host)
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

// protegerEAutenticar usa TLS sempre que o servidor oferece. Sem TLS, o PlainAuth se recusa a
// mandar a senha pela rede.
func (enviador *EnviadorSmtp) protegerEAutenticar(cliente *smtp.Client) error {
	if ofereceTls, _ := cliente.Extension(extensaoStartTls); ofereceTls {
		configuracaoTls := &tls.Config{ServerName: enviador.host, RootCAs: enviador.certificadosConfiaveis}
		if erro := cliente.StartTLS(configuracaoTls); erro != nil {
			return fmt.Errorf("proteger a conexao SMTP com TLS: %w", erro)
		}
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
