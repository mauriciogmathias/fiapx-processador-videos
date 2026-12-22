// Package dominio guarda as regras da notificacao de erro (RF08, RL10), em Go puro.
package dominio

import (
	"errors"
	"fmt"
	"net/mail"
	"uuid"
)

// ErroNotificacaoInvalida indica um pedido que nunca vai poder ser enviado: repetir nao adianta.
var ErroNotificacaoInvalida = errors.New("notificacao invalida")

const assuntoErroVideo = "Não foi possível processar o seu vídeo"

// Notificacao avisa o dono de que o processamento do video terminou em erro. Ha no maximo uma por
// video, porque ERRO e um status final.
type Notificacao struct {
	IdentificadorVideo uuid.UUID
	EmailDestinatario  string
	NomeUsuario        string
	NomeArquivo        string
	MensagemErro       string
}

// Validar exige o que o e-mail usa; o endereco segue a mesma regra do cadastro (RL01).
func (notificacao Notificacao) Validar() error {
	if notificacao.IdentificadorVideo == uuid.Nil() {
		return fmt.Errorf("%w: sem o video", ErroNotificacaoInvalida)
	}
	if notificacao.NomeUsuario == "" || notificacao.NomeArquivo == "" || notificacao.MensagemErro == "" {
		return fmt.Errorf("%w: nome do usuario, nome do arquivo e mensagem sao obrigatorios", ErroNotificacaoInvalida)
	}
	enderecoLido, erro := mail.ParseAddress(notificacao.EmailDestinatario)
	if erro != nil || enderecoLido.Name != "" || enderecoLido.Address != notificacao.EmailDestinatario {
		return fmt.Errorf("%w: e-mail do destinatario", ErroNotificacaoInvalida)
	}
	return nil
}

func (notificacao Notificacao) Assunto() string {
	return assuntoErroVideo
}

func (notificacao Notificacao) Texto() string {
	return fmt.Sprintf(`Olá, %s!

Não foi possível processar o vídeo "%s".

Motivo: %s

Este é um e-mail automático do FIAP X. Não é preciso responder.
`, notificacao.NomeUsuario, notificacao.NomeArquivo, notificacao.MensagemErro)
}
