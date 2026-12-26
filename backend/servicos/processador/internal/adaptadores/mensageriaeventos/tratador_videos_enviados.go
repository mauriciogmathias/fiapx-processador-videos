// Package mensageriaeventos liga o processador a fila: recebe o video.enviado, publica os eventos
// de status e responde ao broker conforme a tabela de docs/contratos/eventos.md.
package mensageriaeventos

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/casosdeuso"
)

const (
	// FilaVideosEnviados e a fila consumida pelo processador (infra/mensageria/definicoes.json).
	FilaVideosEnviados = "processador.videos-enviados"
	// CreditosConsumo: uma mensagem por vez, porque o ffmpeg ja usa a CPU toda; o paralelismo vem
	// de mais replicas (RF04, RL11).
	CreditosConsumo = 1
	// tempoMaximoTratamento cobre o que o tempo maximo do ffmpeg nao cobre: um armazenamento que
	// trava no meio do download ou do envio. Menor que o tempo de consumo da fila (10 min), que
	// libera a mensagem sem contar a falha (ADR 0018).
	tempoMaximoTratamento = 9 * time.Minute
)

type processadorVideos interface {
	Executar(contexto context.Context, pedido casosdeuso.PedidoProcessamento) error
}

type TratadorVideosEnviados struct {
	processador processadorVideos
	metricas    *MetricasProcessamento
	registrador *slog.Logger
	obterAgora  func() time.Time
}

func NovoTratadorVideosEnviados(processador processadorVideos, metricasProcessamento *MetricasProcessamento, registrador *slog.Logger, obterAgora func() time.Time) *TratadorVideosEnviados {
	return &TratadorVideosEnviados{processador: processador, metricas: metricasProcessamento, registrador: registrador, obterAgora: obterAgora}
}

// Tratar so responde Aceitar depois de o broker aceitar o resultado, video.processado ou
// video.falhou. A falha permanente nao e descartada: a mensagem morta iria por outra fila e poderia
// chegar antes do video.falhou, trocando o motivo real por FALHA_PROCESSAMENTO. O original ausente
// e descartado, porque ali a mensagem morta e o unico aviso ao servico de videos.
func (tratador *TratadorVideosEnviados) Tratar(contexto context.Context, entrega mensageria.Entrega) mensageria.Resposta {
	pedido, erro := lerPedido(entrega)
	if erro != nil {
		tratador.registrador.WarnContext(contexto, "mensagem invalida descartada", "tentativa", entrega.NumeroTentativa, "erro", erro)
		return mensageria.Descartar
	}
	rastreamento.AnotarTrechoAtual(contexto, rastreamento.Atributos{rastreamento.AtributoVideo: pedido.IdentificadorVideo.String()})
	registrador := tratador.registrador.With("idVideo", pedido.IdentificadorVideo, "tentativa", pedido.Tentativa)
	tratador.metricas.registrarInicio()
	inicio := tratador.obterAgora()
	contextoLimitado, cancelar := context.WithTimeout(contexto, tempoMaximoTratamento)
	defer cancelar()
	erro = tratador.processador.Executar(contextoLimitado, pedido)
	duracao := tratador.obterAgora().Sub(inicio)
	resultado, resposta := classificarResultado(erro)
	tratador.metricas.registrarFim(resultado, duracao)
	switch resultado {
	case resultadoConcluido:
		registrador.InfoContext(contexto, "video processado", "duracaoMs", duracao.Milliseconds())
	case resultadoRecusado:
		registrador.WarnContext(contexto, "video recusado; o motivo foi publicado", "duracaoMs", duracao.Milliseconds(), "erro", erro)
	case resultadoSemOriginal:
		registrador.WarnContext(contexto, "video sem o original; a mensagem foi descartada", "duracaoMs", duracao.Milliseconds(), "erro", erro)
	default:
		registrador.WarnContext(contexto, "falha temporaria no processamento; a mensagem sera repetida", "duracaoMs", duracao.Milliseconds(), "erro", erro)
	}
	return resposta
}

func classificarResultado(erro error) (resultado string, resposta mensageria.Resposta) {
	switch {
	case erro == nil:
		return resultadoConcluido, mensageria.Aceitar
	case errors.Is(erro, casosdeuso.ErroFalhaPermanente):
		return resultadoRecusado, mensageria.Aceitar
	case errors.Is(erro, casosdeuso.ErroVideoOriginalAusente):
		return resultadoSemOriginal, mensageria.Descartar
	default:
		return resultadoFalhaTemporaria, mensageria.RepetirComFalha
	}
}

func lerPedido(entrega mensageria.Entrega) (casosdeuso.PedidoProcessamento, error) {
	envelope, erro := eventos.Decodificar(entrega.Corpo)
	if erro != nil {
		return casosdeuso.PedidoProcessamento{}, erro
	}
	if envelope.Tipo != eventos.TipoVideoEnviado {
		return casosdeuso.PedidoProcessamento{}, fmt.Errorf("%w: tipo %s inesperado nesta fila", eventos.ErroEnvelopeInvalido, envelope.Tipo)
	}
	var enviado eventos.VideoEnviado
	if erro := envelope.LerDados(&enviado); erro != nil {
		return casosdeuso.PedidoProcessamento{}, erro
	}
	if enviado.IdentificadorVideo == uuid.Nil() || enviado.ChaveObjetoVideo == "" {
		return casosdeuso.PedidoProcessamento{}, fmt.Errorf("%w: idVideo e chaveObjetoVideo sao obrigatorios", eventos.ErroEnvelopeInvalido)
	}
	return casosdeuso.PedidoProcessamento{
		IdentificadorVideo: enviado.IdentificadorVideo,
		ChaveObjetoVideo:   enviado.ChaveObjetoVideo,
		Tentativa:          entrega.NumeroTentativa,
	}, nil
}
