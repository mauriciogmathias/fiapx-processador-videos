// Package dominio guarda as regras e os textos dos e-mails enviados ao usuario: video finalizado
// (RF08, RL10, RL19) e senha nova (RL20). E Go puro.
package dominio

import (
	"errors"
	"fmt"
	"net/mail"
	"time"
	"uuid"
)

// ErroNotificacaoInvalida indica um pedido que nunca vai poder ser enviado: repetir nao adianta.
var ErroNotificacaoInvalida = errors.New("notificacao invalida")

const formatoDataHora = "02/01/2006 às 15:04"

// horarioBrasilia e fixo porque o Brasil nao tem horario de verao desde 2019; assim o servico nao
// depende do banco de fusos horarios, que a imagem de execucao nao traz.
var horarioBrasilia = time.FixedZone("BRT", -3*60*60)

// Notificacao e um aviso que vira um unico e-mail.
type Notificacao interface {
	Validar() error
	MontarEmail() Email
}

// Email leva o identificador da notificacao, que impede o segundo envio do mesmo aviso.
type Email struct {
	Identificador uuid.UUID
	Destinatario  string
	Assunto       string
	Texto         string
}

// validarDestinatario segue a mesma regra do cadastro (RL01).
func validarDestinatario(email string) error {
	enderecoLido, erro := mail.ParseAddress(email)
	if erro != nil || enderecoLido.Name != "" || enderecoLido.Address != email {
		return fmt.Errorf("%w: e-mail do destinatario", ErroNotificacaoInvalida)
	}
	return nil
}

func montarTexto(nomeUsuario string, conteudo string) string {
	return fmt.Sprintf(`Olá, %s!

%s

Este é um e-mail automático do FIAP X. Não é preciso responder.
`, nomeUsuario, conteudo)
}

func formatarDataHora(momento time.Time) string {
	return momento.In(horarioBrasilia).Format(formatoDataHora) + " (horário de Brasília)"
}
