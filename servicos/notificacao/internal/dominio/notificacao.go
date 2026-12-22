// Package dominio guarda as regras do aviso de video finalizado (RF08, RL10, RL19), em Go puro.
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

// Status finais de um video, com os mesmos nomes do servico de videos.
const (
	StatusConcluido = "CONCLUIDO"
	StatusErro      = "ERRO"
)

const (
	assuntoVideoConcluido = "As imagens do seu vídeo estão prontas"
	assuntoErroVideo      = "Não foi possível processar o seu vídeo"
	formatoDataHora       = "02/01/2006 às 15:04"
)

// horarioBrasilia e fixo porque o Brasil nao tem horario de verao desde 2019; assim o servico nao
// depende do banco de fusos horarios, que a imagem de execucao nao traz.
var horarioBrasilia = time.FixedZone("BRT", -3*60*60)

// Notificacao avisa o dono de que o processamento do video terminou. Ha no maximo uma por video,
// porque CONCLUIDO e ERRO sao finais.
type Notificacao struct {
	IdentificadorVideo uuid.UUID
	EmailDestinatario  string
	NomeUsuario        string
	NomeArquivo        string
	Status             string
	// QuantidadeFrames e DisponivelAte so existem em CONCLUIDO.
	QuantidadeFrames int
	DisponivelAte    time.Time
	// MensagemErro so existe em ERRO.
	MensagemErro string
}

// Validar exige o que o e-mail usa; o endereco segue a mesma regra do cadastro (RL01).
func (notificacao Notificacao) Validar() error {
	if notificacao.IdentificadorVideo == uuid.Nil() {
		return fmt.Errorf("%w: sem o video", ErroNotificacaoInvalida)
	}
	if notificacao.NomeUsuario == "" || notificacao.NomeArquivo == "" {
		return fmt.Errorf("%w: nome do usuario e nome do arquivo sao obrigatorios", ErroNotificacaoInvalida)
	}
	if erro := notificacao.validarResultado(); erro != nil {
		return erro
	}
	enderecoLido, erro := mail.ParseAddress(notificacao.EmailDestinatario)
	if erro != nil || enderecoLido.Name != "" || enderecoLido.Address != notificacao.EmailDestinatario {
		return fmt.Errorf("%w: e-mail do destinatario", ErroNotificacaoInvalida)
	}
	return nil
}

func (notificacao Notificacao) validarResultado() error {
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

func (notificacao Notificacao) Assunto() string {
	if notificacao.Status == StatusConcluido {
		return assuntoVideoConcluido
	}
	return assuntoErroVideo
}

func (notificacao Notificacao) Texto() string {
	return fmt.Sprintf(`Olá, %s!

%s

Este é um e-mail automático do FIAP X. Não é preciso responder.
`, notificacao.NomeUsuario, notificacao.descreverResultado())
}

func (notificacao Notificacao) descreverResultado() string {
	if notificacao.Status == StatusConcluido {
		return fmt.Sprintf(`O vídeo "%s" foi processado.

Imagens extraídas: %d

Entre no FIAP X para baixar o arquivo .zip. Ele fica disponível até %s (horário de Brasília).`,
			notificacao.NomeArquivo, notificacao.QuantidadeFrames, notificacao.DisponivelAte.In(horarioBrasilia).Format(formatoDataHora))
	}
	return fmt.Sprintf(`Não foi possível processar o vídeo "%s".

Motivo: %s`, notificacao.NomeArquivo, notificacao.MensagemErro)
}
