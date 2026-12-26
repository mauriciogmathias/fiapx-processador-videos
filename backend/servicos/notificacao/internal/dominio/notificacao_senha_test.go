package dominio

import (
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"
)

func montarNotificacaoSenha() NotificacaoSenha {
	return NotificacaoSenha{
		IdentificadorPedido: uuid.MustParse("0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f"),
		EmailDestinatario:   "maria@exemplo.com",
		NomeUsuario:         "maria.silva",
		Link:                "http://localhost:8080/#/nova-senha/CODIGO",
		ExpiraEm:            time.Date(2026, time.December, 23, 1, 30, 0, 0, time.UTC),
	}
}

func TestNotificacaoSenha(t *testing.T) {
	t.Run("deve levar o nome de usuario, o link e ate quando ele vale (RL20)", func(t *testing.T) {
		notificacao := montarNotificacaoSenha()
		if erro := notificacao.Validar(); erro != nil {
			t.Fatal(erro)
		}
		email := notificacao.MontarEmail()
		if email.Identificador != notificacao.IdentificadorPedido || email.Destinatario != notificacao.EmailDestinatario || email.Assunto != assuntoSenhaNova {
			t.Fatalf("e-mail inesperado: %+v", email)
		}
		for _, trecho := range []string{"Seu nome de usuário: maria.silva\n", "\n" + notificacao.Link + "\n", "22/12/2026 às 22:30 (horário de Brasília)"} {
			if !strings.Contains(email.Texto, trecho) {
				t.Errorf("o texto devia conter %q:\n%s", trecho, email.Texto)
			}
		}
	})

	casosInvalidos := map[string]func(notificacao *NotificacaoSenha){
		"deve recusar sem o pedido":          func(notificacao *NotificacaoSenha) { notificacao.IdentificadorPedido = uuid.Nil() },
		"deve recusar sem o nome do usuario": func(notificacao *NotificacaoSenha) { notificacao.NomeUsuario = "" },
		"deve recusar sem o link":            func(notificacao *NotificacaoSenha) { notificacao.Link = "" },
		"deve recusar sem a validade":        func(notificacao *NotificacaoSenha) { notificacao.ExpiraEm = time.Time{} },
		"deve recusar e-mail invalido":       func(notificacao *NotificacaoSenha) { notificacao.EmailDestinatario = "sem arroba" },
	}
	for nome, estragar := range casosInvalidos {
		t.Run(nome, func(t *testing.T) {
			notificacao := montarNotificacaoSenha()
			estragar(&notificacao)
			erro := notificacao.Validar()
			if !errors.Is(erro, ErroNotificacaoInvalida) || strings.Contains(erro.Error(), "CODIGO") {
				t.Fatalf("esperava ErroNotificacaoInvalida sem o link, recebeu %v", erro)
			}
		})
	}
}
