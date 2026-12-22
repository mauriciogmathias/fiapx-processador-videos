package enviadorsmtp

import (
	"bytes"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/notificacao/internal/dominio"
)

const (
	codificacaoTexto = "utf-8"
	quebraLinhaEmail = "\r\n"
)

// montarMensagem escreve o e-mail em texto puro no formato da RFC 5322. O Message-ID vem do video:
// se o e-mail sair duas vezes, quem recebe consegue reconhecer a repeticao.
func montarMensagem(remetente mail.Address, notificacao dominio.Notificacao, momento time.Time) ([]byte, error) {
	destinatario := mail.Address{Address: notificacao.EmailDestinatario}
	dominioRemetente := remetente.Address[strings.LastIndex(remetente.Address, "@")+1:]
	cabecalhos := []string{
		"From: " + remetente.String(),
		"To: " + destinatario.String(),
		"Subject: " + mime.QEncoding.Encode(codificacaoTexto, notificacao.Assunto()),
		"Date: " + momento.Format(time.RFC1123Z),
		"Message-ID: <" + notificacao.IdentificadorVideo.String() + "@" + dominioRemetente + ">",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=" + codificacaoTexto,
		"Content-Transfer-Encoding: quoted-printable",
	}
	var mensagem bytes.Buffer
	mensagem.WriteString(strings.Join(cabecalhos, quebraLinhaEmail) + quebraLinhaEmail + quebraLinhaEmail)
	escritorCorpo := quotedprintable.NewWriter(&mensagem)
	if _, erro := escritorCorpo.Write([]byte(notificacao.Texto())); erro != nil {
		return nil, fmt.Errorf("escrever o corpo do e-mail: %w", erro)
	}
	if erro := escritorCorpo.Close(); erro != nil {
		return nil, fmt.Errorf("fechar o corpo do e-mail: %w", erro)
	}
	return mensagem.Bytes(), nil
}
