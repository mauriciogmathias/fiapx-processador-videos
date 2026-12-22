package dominio

import (
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"
)

func montarNotificacaoValida() Notificacao {
	return Notificacao{
		IdentificadorVideo: uuid.MustParse("0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f"),
		EmailDestinatario:  "maria@exemplo.com",
		NomeUsuario:        "maria.silva",
		NomeArquivo:        "aula ção.mp4",
		Status:             StatusErro,
		MensagemErro:       "O arquivo enviado não pôde ser lido como vídeo.",
	}
}

func montarNotificacaoConcluido() Notificacao {
	notificacao := montarNotificacaoValida()
	notificacao.Status, notificacao.MensagemErro = StatusConcluido, ""
	notificacao.QuantidadeFrames = 245
	notificacao.DisponivelAte = time.Date(2026, time.December, 30, 1, 30, 0, 0, time.UTC)
	return notificacao
}

func TestValidarNotificacao(t *testing.T) {
	t.Run("deve aceitar o pedido completo de cada status final", func(t *testing.T) {
		for _, notificacao := range []Notificacao{montarNotificacaoValida(), montarNotificacaoConcluido()} {
			if erro := notificacao.Validar(); erro != nil {
				t.Errorf("%s: %v", notificacao.Status, erro)
			}
		}
	})

	casosInvalidos := map[string]func(notificacao *Notificacao){
		"deve recusar sem o video":               func(notificacao *Notificacao) { notificacao.IdentificadorVideo = uuid.Nil() },
		"deve recusar sem o nome do usuario":     func(notificacao *Notificacao) { notificacao.NomeUsuario = "" },
		"deve recusar sem o nome do arquivo":     func(notificacao *Notificacao) { notificacao.NomeArquivo = "" },
		"deve recusar sem a mensagem":            func(notificacao *Notificacao) { notificacao.MensagemErro = "" },
		"deve recusar um status que nao e final": func(notificacao *Notificacao) { notificacao.Status = "PROCESSANDO" },
		"deve recusar CONCLUIDO sem os frames": func(notificacao *Notificacao) {
			*notificacao = montarNotificacaoConcluido()
			notificacao.QuantidadeFrames = 0
		},
		"deve recusar CONCLUIDO sem o prazo do zip": func(notificacao *Notificacao) {
			*notificacao = montarNotificacaoConcluido()
			notificacao.DisponivelAte = time.Time{}
		},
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

	t.Run("deve dizer quantas imagens e ate quando baixar, no horario de Brasilia (RL19)", func(t *testing.T) {
		notificacao := montarNotificacaoConcluido()
		for _, trecho := range []string{notificacao.NomeUsuario, notificacao.NomeArquivo, "245", "29/12/2026 às 22:30 (horário de Brasília)"} {
			if !strings.Contains(notificacao.Texto(), trecho) {
				t.Errorf("o texto devia conter %q:\n%s", trecho, notificacao.Texto())
			}
		}
		if strings.Contains(notificacao.Texto(), "Motivo") || notificacao.Assunto() == montarNotificacaoValida().Assunto() {
			t.Errorf("o aviso de conclusao nao pode parecer um erro: %s\n%s", notificacao.Assunto(), notificacao.Texto())
		}
	})
}
