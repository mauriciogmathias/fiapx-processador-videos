// Package mensageriaeventos liga o servico de videos a fila: aplica os eventos de status e as
// mensagens mortas aos videos e publica a outbox, respondendo ao broker conforme a tabela de
// docs/contratos/eventos.md.
package mensageriaeventos

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

type atualizadorStatus interface {
	MarcarProcessando(contexto context.Context, identificadorVideo uuid.UUID) error
	MarcarConcluido(contexto context.Context, identificadorVideo uuid.UUID, chaveObjetoZip string, quantidadeFrames int) error
	MarcarErro(contexto context.Context, identificadorVideo uuid.UUID, motivo dominio.MotivoErro) error
}

var erroTipoInesperado = errors.New("tipo de evento inesperado nesta fila")

// errosPermanentes nunca mudam com uma nova tentativa: a mensagem vai para as mortas, onde
// fica para inspecao, em vez de ocupar a fila.
var errosPermanentes = []error{
	eventos.ErroEnvelopeInvalido,
	erroTipoInesperado,
	dominio.ErroVideoNaoEncontrado,
	dominio.ErroResultadoInvalido,
	dominio.ErroMotivoDesconhecido,
}

type TratadorEventos struct {
	atualizador atualizadorStatus
	registrador *slog.Logger
}

func NovoTratadorEventos(atualizador atualizadorStatus, registrador *slog.Logger) *TratadorEventos {
	return &TratadorEventos{atualizador: atualizador, registrador: registrador}
}

// TratarEventoStatus consome videos.eventos-status. Eventos repetidos ou atrasados sao aceitos
// sem mudar nada: a maquina de estados do dominio ja os ignora.
func (tratador *TratadorEventos) TratarEventoStatus(contexto context.Context, entrega mensageria.Entrega) mensageria.Resposta {
	return tratador.responder(contexto, entrega, tratador.aplicarEventoStatus(contexto, entrega.Corpo))
}

// TratarMensagemMorta consome videos.mensagens-mortas: o video.enviado que esgotou as tentativas
// ou foi descartado pelo processador vira ERRO com FALHA_PROCESSAMENTO, se ainda nao for final.
func (tratador *TratadorEventos) TratarMensagemMorta(contexto context.Context, entrega mensageria.Entrega) mensageria.Resposta {
	return tratador.responder(contexto, entrega, tratador.aplicarMensagemMorta(contexto, entrega.Corpo))
}

func (tratador *TratadorEventos) aplicarEventoStatus(contexto context.Context, corpo []byte) error {
	envelope, erro := eventos.Decodificar(corpo)
	if erro != nil {
		return erro
	}
	switch envelope.Tipo {
	case eventos.TipoVideoProcessando:
		var processando eventos.VideoProcessando
		if erro := envelope.LerDados(&processando); erro != nil {
			return erro
		}
		anotarVideo(contexto, processando.IdentificadorVideo)
		return tratador.atualizador.MarcarProcessando(contexto, processando.IdentificadorVideo)
	case eventos.TipoVideoProcessado:
		var processado eventos.VideoProcessado
		if erro := envelope.LerDados(&processado); erro != nil {
			return erro
		}
		anotarVideo(contexto, processado.IdentificadorVideo)
		return tratador.atualizador.MarcarConcluido(contexto, processado.IdentificadorVideo, processado.ChaveObjetoZip, processado.QuantidadeFrames)
	case eventos.TipoVideoFalhou:
		var falha eventos.VideoFalhou
		if erro := envelope.LerDados(&falha); erro != nil {
			return erro
		}
		anotarVideo(contexto, falha.IdentificadorVideo)
		return tratador.atualizador.MarcarErro(contexto, falha.IdentificadorVideo, dominio.MotivoErro(falha.CodigoMotivo))
	default:
		return fmt.Errorf("%w: %s", erroTipoInesperado, envelope.Tipo)
	}
}

func (tratador *TratadorEventos) aplicarMensagemMorta(contexto context.Context, corpo []byte) error {
	envelope, erro := eventos.Decodificar(corpo)
	if erro != nil {
		return erro
	}
	if envelope.Tipo != eventos.TipoVideoEnviado {
		return fmt.Errorf("%w: %s", erroTipoInesperado, envelope.Tipo)
	}
	var enviado eventos.VideoEnviado
	if erro := envelope.LerDados(&enviado); erro != nil {
		return erro
	}
	anotarVideo(contexto, enviado.IdentificadorVideo)
	return tratador.atualizador.MarcarErro(contexto, enviado.IdentificadorVideo, dominio.MotivoFalhaProcessamento)
}

func anotarVideo(contexto context.Context, identificadorVideo uuid.UUID) {
	rastreamento.AnotarTrechoAtual(contexto, rastreamento.Atributos{rastreamento.AtributoVideo: identificadorVideo.String()})
}

func (tratador *TratadorEventos) responder(contexto context.Context, entrega mensageria.Entrega, erro error) mensageria.Resposta {
	if erro == nil {
		return mensageria.Aceitar
	}
	// A conclusao ja foi gravada; repetir o evento nao apagaria o original, que fica para a
	// limpeza periodica (RL15).
	if errors.Is(erro, casosdeuso.ErroApagarOriginalAdiado) {
		tratador.registrador.WarnContext(contexto, "video concluido; o original sera apagado pela limpeza periodica", "erro", erro)
		return mensageria.Aceitar
	}
	for _, erroPermanente := range errosPermanentes {
		if errors.Is(erro, erroPermanente) {
			tratador.registrador.WarnContext(contexto, "mensagem descartada", "tentativa", entrega.NumeroTentativa, "erro", erro)
			return mensageria.Descartar
		}
	}
	tratador.registrador.WarnContext(contexto, "falha temporaria ao tratar a mensagem; ela sera repetida", "tentativa", entrega.NumeroTentativa, "erro", erro)
	return mensageria.RepetirComFalha
}

// Filas consumidas pelo servico de videos (infra/mensageria/definicoes.json).
const (
	FilaEventosStatus   = "videos.eventos-status"
	FilaMensagensMortas = "videos.mensagens-mortas"
)
