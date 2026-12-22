package dominio

import (
	"errors"
	"strings"
	"testing"
	"uuid"
)

func montarNotificacaoValida() Notificacao {
	return Notificacao{
		IdentificadorVideo: uuid.MustParse("0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f"),
		EmailDestinatario:  "maria@exemplo.com",
		NomeUsuario:        "maria.silva",
		NomeArquivo:        "aula ção.mp4",
		MensagemErro:       "O arquivo enviado não pôde ser lido como vídeo.",
	}
}

func TestValidarNotificacao(t *testing.T) {
	t.Run("deve aceitar o pedido completo", func(t *testing.T) {
		if erro := montarNotificacaoValida().Validar(); erro != nil {
			t.Fatal(erro)
		}
	})

	casosInvalidos := map[string]func(notificacao *Notificacao){
		"deve recusar sem o video":                 func(notificacao *Notificacao) { notificacao.IdentificadorVideo = uuid.Nil() },
		"deve recusar sem o nome do usuario":       func(notificacao *Notificacao) { notificacao.NomeUsuario = "" },
		"deve recusar sem o nome do arquivo":       func(notificacao *Notificacao) { notificacao.NomeArquivo = "" },
		"deve recusar sem a mensagem":              func(notificacao *Notificacao) { notificacao.MensagemErro = "" },
		"deve recusar sem o e-mail":                func(notificacao *Notificacao) { notificacao.EmailDestinatario = "" },
		"deve recusar e-mail com nome de exibicao": func(notificacao *Notificacao) { notificacao.EmailDestinatario = "Maria <maria@exemplo.com>" },
		"deve recusar e-mail que injeta outro cabecalho": func(notificacao *Notificacao) {
			notificacao.EmailDestinatario = "maria@exemplo.com\r\nBcc: outro@exemplo.com"
		},
	}
	for nome, estragar := range casosInvalidos {
		t.Run(nome, func(t *testing.T) {
			notificacao := montarNotificacaoValida()
			estragar(&notificacao)
			if erro := notificacao.Validar(); !errors.Is(erro, ErroNotificacaoInvalida) {
				t.Fatalf("esperava ErroNotificacaoInvalida, recebeu %v", erro)
			}
		})
	}
}

func TestTextoNotificacao(t *testing.T) {
	t.Run("deve dizer a quem, qual video e por que falhou (RF08)", func(t *testing.T) {
		notificacao := montarNotificacaoValida()
		for _, trecho := range []string{notificacao.NomeUsuario, notificacao.NomeArquivo, notificacao.MensagemErro} {
			if !strings.Contains(notificacao.Texto(), trecho) {
				t.Errorf("o texto devia conter %q:\n%s", trecho, notificacao.Texto())
			}
		}
	})
}
