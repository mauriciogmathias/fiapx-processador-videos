package dominio

import (
	"fmt"
	"time"
	"uuid"
)

const assuntoSenhaNova = "Crie uma senha nova no FIAP X"

// NotificacaoSenha leva o link para criar uma senha nova (RL20). O link da acesso a conta: nenhuma
// mensagem de erro pode repeti-lo.
type NotificacaoSenha struct {
	IdentificadorPedido uuid.UUID
	EmailDestinatario   string
	NomeUsuario         string
	Link                string
	ExpiraEm            time.Time
}

func (notificacao NotificacaoSenha) Validar() error {
	if notificacao.IdentificadorPedido == uuid.Nil() {
		return fmt.Errorf("%w: sem o pedido", ErroNotificacaoInvalida)
	}
	if notificacao.NomeUsuario == "" || notificacao.Link == "" || notificacao.ExpiraEm.IsZero() {
		return fmt.Errorf("%w: nome do usuario, link e validade sao obrigatorios", ErroNotificacaoInvalida)
	}
	return validarDestinatario(notificacao.EmailDestinatario)
}

func (notificacao NotificacaoSenha) MontarEmail() Email {
	conteudo := fmt.Sprintf(`Recebemos um pedido para criar uma senha nova para a sua conta.

Seu nome de usuário: %s

Para criar a senha, abra este link:
%s

O link vale até %s e só funciona uma vez. Se você pediu mais de um, só o último funciona.

Se não foi você quem pediu, ignore este e-mail: a sua senha continua a mesma.`,
		notificacao.NomeUsuario, notificacao.Link, formatarDataHora(notificacao.ExpiraEm))
	return Email{
		Identificador: notificacao.IdentificadorPedido,
		Destinatario:  notificacao.EmailDestinatario,
		Assunto:       assuntoSenhaNova,
		Texto:         montarTexto(notificacao.NomeUsuario, conteudo),
	}
}
