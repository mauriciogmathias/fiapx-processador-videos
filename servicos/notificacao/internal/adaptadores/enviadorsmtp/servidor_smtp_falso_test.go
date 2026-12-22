package enviadorsmtp

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
)

// servidorSmtpFalso atende uma conversa SMTP e guarda o que recebeu. Simula as falhas que o
// Mailpit dos testes ponta a ponta nao simula.
type servidorSmtpFalso struct {
	ouvinte net.Listener
	// respostas troca a resposta padrao de um comando, como "RCPT".
	respostas map[string]string
	// mudo aceita a conexao e nunca responde.
	mudo bool
	// certificado, se definido, faz o servidor oferecer STARTTLS e AUTH.
	certificado *tls.Certificate
	encerrado   chan struct{}

	comandos  []string
	mensagem  string
	comTls    bool
	erroFinal error
}

func iniciarServidorSmtpFalso(t *testing.T, servidor *servidorSmtpFalso) *servidorSmtpFalso {
	t.Helper()
	ouvinte, erro := net.Listen("tcp", "127.0.0.1:0")
	if erro != nil {
		t.Fatalf("abrir o servidor SMTP falso: %v", erro)
	}
	servidor.ouvinte, servidor.encerrado = ouvinte, make(chan struct{})
	go func() {
		defer close(servidor.encerrado)
		servidor.erroFinal = servidor.atender()
	}()
	t.Cleanup(func() {
		if erro := ouvinte.Close(); erro != nil {
			t.Errorf("fechar o servidor SMTP falso: %v", erro)
		}
		<-servidor.encerrado
	})
	return servidor
}

func (servidor *servidorSmtpFalso) endereco() string { return servidor.ouvinte.Addr().String() }

func (servidor *servidorSmtpFalso) esperarFimSemErro(t *testing.T) {
	t.Helper()
	<-servidor.encerrado
	if servidor.erroFinal != nil {
		t.Fatalf("conversa com o servidor SMTP falso: %v", servidor.erroFinal)
	}
}

func (servidor *servidorSmtpFalso) atender() (erroFinal error) {
	conexao, erro := servidor.ouvinte.Accept()
	if erro != nil {
		return erro
	}
	defer func() {
		if erro := conexao.Close(); erro != nil && erroFinal == nil {
			erroFinal = erro
		}
	}()
	leitor := bufio.NewReader(conexao)
	if servidor.mudo {
		_, erro := leitor.ReadString('\n')
		return erro
	}
	resposta := "220 falso pronto"
	for {
		if _, erro := fmt.Fprintf(conexao, "%s\r\n", resposta); erro != nil {
			return erro
		}
		linha, erro := leitor.ReadString('\n')
		if erro != nil {
			return erro
		}
		linha = strings.TrimSpace(linha)
		servidor.comandos = append(servidor.comandos, linha)
		comando, _, _ := strings.Cut(linha, " ")
		if respostaTrocada, trocada := servidor.respostas[comando]; trocada {
			resposta = respostaTrocada
			continue
		}
		switch comando {
		case "EHLO":
			resposta = servidor.listarExtensoes()
		case "STARTTLS":
			if _, erro := fmt.Fprint(conexao, "220 pode comecar\r\n"); erro != nil {
				return erro
			}
			conexaoTls := tls.Server(conexao, &tls.Config{Certificates: []tls.Certificate{*servidor.certificado}})
			conexao, leitor, servidor.comTls = conexaoTls, bufio.NewReader(conexaoTls), true
			linha, erro := leitor.ReadString('\n')
			if erro != nil {
				return erro
			}
			servidor.comandos = append(servidor.comandos, strings.TrimSpace(linha))
			resposta = servidor.listarExtensoes()
		case "AUTH":
			resposta = "235 autenticado"
		case "DATA":
			if _, erro := fmt.Fprint(conexao, "354 pode mandar\r\n"); erro != nil {
				return erro
			}
			if erro := servidor.lerMensagem(leitor); erro != nil {
				return erro
			}
			resposta = "250 aceito"
			if respostaFim, trocada := servidor.respostas["FIM"]; trocada {
				resposta = respostaFim
			}
		case "QUIT":
			_, erro := fmt.Fprint(conexao, "221 ate logo\r\n")
			return erro
		default:
			resposta = "250 ok"
		}
	}
}

func (servidor *servidorSmtpFalso) listarExtensoes() string {
	if servidor.certificado == nil {
		return "250 falso"
	}
	if !servidor.comTls {
		return "250-falso\r\n250 STARTTLS"
	}
	return "250-falso\r\n250 AUTH PLAIN"
}

func (servidor *servidorSmtpFalso) lerMensagem(leitor *bufio.Reader) error {
	for {
		linha, erro := leitor.ReadString('\n')
		if erro != nil {
			return erro
		}
		if linha == ".\r\n" {
			return nil
		}
		servidor.mensagem += linha
	}
}

// obterCertificadoTeste aproveita o certificado de 127.0.0.1 que o httptest ja traz.
func obterCertificadoTeste(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	servidorHttp := httptest.NewTLSServer(nil)
	defer servidorHttp.Close()
	certificadosConfiaveis := x509.NewCertPool()
	certificadosConfiaveis.AddCert(servidorHttp.Certificate())
	return servidorHttp.TLS.Certificates[0], certificadosConfiaveis
}
