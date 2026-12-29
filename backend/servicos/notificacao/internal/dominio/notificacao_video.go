package dominio

import (
	"fmt"
	"time"
	"uuid"
)

// Status finais de um video, com os mesmos nomes do servico de videos.
const (
	StatusConcluido = "CONCLUIDO"
	StatusErro      = "ERRO"
)

const (
	assuntoVideoConcluido = "As imagens do seu vídeo estão prontas"
	assuntoErroVideo      = "Não foi possível processar o seu vídeo"
)

// NotificacaoVideo avisa o dono de que o processamento do video terminou. Ha no maximo uma por video,
// porque CONCLUIDO e ERRO sao finais.
type NotificacaoVideo struct {
	IdentificadorVideo uuid.UUID
	EmailDestinatario  string
	NomeUsuario        string
	NomeArquivo        string
	Status             string
	// QuantidadeFrames e DisponivelAte so existem em CONCLUIDO.
	QuantidadeFrames int
	DisponivelAte    time.Time
	// LinkPagina leva a pagina de videos, onde a pessoa baixa o zip ou envia outro video.
	LinkPagina string
	// MensagemErro so existe em ERRO.
	MensagemErro string
}

// Validar exige o que o e-mail usa.
func (notificacao NotificacaoVideo) Validar() error {
	if notificacao.IdentificadorVideo == uuid.Nil() {
		return fmt.Errorf("%w: sem o video", ErroNotificacaoInvalida)
	}
	if notificacao.NomeUsuario == "" || notificacao.NomeArquivo == "" || notificacao.LinkPagina == "" {
		return fmt.Errorf("%w: nome do usuario, nome do arquivo e link da pagina sao obrigatorios", ErroNotificacaoInvalida)
	}
	if erro := notificacao.validarResultado(); erro != nil {
		return erro
	}
	return validarDestinatario(notificacao.EmailDestinatario)
}

func (notificacao NotificacaoVideo) validarResultado() error {
	switch notificacao.Status {
	case StatusConcluido:
		if notificacao.QuantidadeFrames <= 0 || notificacao.DisponivelAte.IsZero() {
			return fmt.Errorf("%w: quantidade de frames e prazo sao obrigatorios em %s", ErroNotificacaoInvalida, StatusConcluido)
		}
	case StatusErro:
		if notificacao.MensagemErro == "" {
			return fmt.Errorf("%w: a mensagem e obrigatoria em %s", ErroNotificacaoInvalida, StatusErro)
		}
	default:
		return fmt.Errorf("%w: status %q nao e final", ErroNotificacaoInvalida, notificacao.Status)
	}
	return nil
}

func (notificacao NotificacaoVideo) MontarEmail() Email {
	assunto := assuntoErroVideo
	if notificacao.Status == StatusConcluido {
		assunto = assuntoVideoConcluido
	}
	return Email{
		Identificador: notificacao.IdentificadorVideo,
		Destinatario:  notificacao.EmailDestinatario,
		Assunto:       assunto,
		Texto:         montarTexto(notificacao.NomeUsuario, notificacao.descreverResultado()),
	}
}

func (notificacao NotificacaoVideo) descreverResultado() string {
	if notificacao.Status == StatusConcluido {
		return fmt.Sprintf(`O vídeo "%s" foi processado.

Imagens extraídas: %d

Para baixar o arquivo .zip, acesse:
%s

Ele fica disponível até %s.`,
			notificacao.NomeArquivo, notificacao.QuantidadeFrames, notificacao.LinkPagina, formatarDataHora(notificacao.DisponivelAte))
	}
	return fmt.Sprintf(`Não foi possível processar o vídeo "%s".

Motivo: %s

Para enviar outro vídeo, acesse:
%s`, notificacao.NomeArquivo, notificacao.MensagemErro, notificacao.LinkPagina)
}
