package mensageria

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/rabbitmq/rabbitmq-amqp-go-client/pkg/rabbitmqamqp"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
)

// Resposta diz ao broker o que fazer com a mensagem, conforme a tabela de
// docs/contratos/eventos.md.
type Resposta int

const (
	// Aceitar: trabalho concluido e resultado gravado; o broker apaga a mensagem.
	Aceitar Resposta = iota
	// RepetirComFalha: falha temporaria; conta para o limite de entregas e a reentrega espera
	// (ADR 0018). Nunca ha devolucao sem marcar falha, que repetiria a mensagem para sempre.
	RepetirComFalha
	// Descartar: falha permanente ou mensagem invalida; vai direto para as mensagens mortas.
	Descartar
)

var nomesRespostas = map[Resposta]string{Aceitar: "aceita", RepetirComFalha: "repetida com falha", Descartar: "descartada"}

const (
	anotacaoContagemEntregas = "x-delivery-count"
	// Pausa entre tentativas de receber enquanto a conexao se recupera, para nao girar em falso.
	pausaAposFalhaRecebimento = time.Second
	// Tempo para o broker registrar a resposta, mesmo com o servico encerrando.
	tempoMaximoResposta = 10 * time.Second
)

// Entrega e a mensagem recebida, com o numero da tentativa: 1 na primeira entrega e mais 1 a
// cada falha marcada.
type Entrega struct {
	Corpo           []byte
	NumeroTentativa int
}

// Tratador processa uma entrega e devolve a resposta; so deve responder depois de gravar o
// resultado.
type Tratador func(contexto context.Context, entrega Entrega) Resposta

// Consumir recebe mensagens da fila ate o contexto acabar. A mensagem em andamento termina mesmo
// com o servico encerrando (desligamento gracioso); a fila nao recebe outra depois disso.
func (conexao *Conexao) Consumir(contexto context.Context, nomeFila string, creditos int32, tratar Tratador) (erroFinal error) {
	consumidor, erro := conexao.conexao.NewConsumer(contexto, nomeFila, &rabbitmqamqp.ConsumerOptions{InitialCredits: creditos})
	if erro != nil {
		return fmt.Errorf("consumir a fila %s: %w", nomeFila, erro)
	}
	defer func() {
		if erro := consumidor.Close(context.WithoutCancel(contexto)); erro != nil && erroFinal == nil {
			erroFinal = fmt.Errorf("fechar o consumidor da fila %s: %w", nomeFila, erro)
		}
	}()
	for {
		contextoEntrega, erro := consumidor.Receive(contexto)
		if contexto.Err() != nil {
			return nil
		}
		if erro != nil {
			conexao.registrador.Warn("falha ao receber da fila; tentando de novo", "fila", nomeFila, "erro", erro)
			esperar(contexto, pausaAposFalhaRecebimento)
			continue
		}
		conexao.processarEntrega(context.WithoutCancel(contexto), nomeFila, contextoEntrega, tratar)
	}
}

func (conexao *Conexao) processarEntrega(contexto context.Context, nomeFila string, contextoEntrega rabbitmqamqp.IDeliveryContext, tratar Tratador) {
	mensagem := contextoEntrega.Message()
	entrega := Entrega{Corpo: mensagem.GetData(), NumeroTentativa: lerNumeroTentativa(mensagem.Annotations)}
	contexto, trecho := rastreamento.IniciarTrecho(
		rastreamento.ContinuarRastro(contexto, lerContextoRastro(mensagem.ApplicationProperties)),
		rastreamento.Consumo, "consumir "+nomeFila, rastreamento.Atributos{"tentativa": strconv.Itoa(entrega.NumeroTentativa)})
	resposta := tratar(contexto, entrega)
	trecho.Encerrar(resposta != Aceitar, rastreamento.Atributos{"resposta": nomesRespostas[resposta]})
	contextoResposta, cancelar := context.WithTimeout(contexto, tempoMaximoResposta)
	defer cancelar()
	// Se a resposta nao chegar ao broker (conexao caida), ele reentrega a mensagem sozinho.
	if erro := responder(contextoResposta, contextoEntrega, resposta); erro != nil {
		conexao.registrador.WarnContext(contexto, "falha ao responder a mensagem", "fila", nomeFila, "resposta", nomesRespostas[resposta], "erro", erro)
	}
}

func responder(contexto context.Context, contextoEntrega rabbitmqamqp.IDeliveryContext, resposta Resposta) error {
	switch resposta {
	case Aceitar:
		return contextoEntrega.Accept(contexto)
	case RepetirComFalha:
		return contextoEntrega.RequeueWithAnnotationsAndDeliveryFailed(contexto, nil, true)
	default:
		return contextoEntrega.Discard(contexto, nil)
	}
}

// lerContextoRastro devolve vazio para a mensagem publicada sem rastro.
func lerContextoRastro(propriedades map[string]any) string {
	contextoRastro, _ := propriedades[propriedadeContextoRastro].(string)
	return contextoRastro
}

// lerNumeroTentativa usa a contagem de falhas do broker; a anotacao nao vem na primeira entrega.
func lerNumeroTentativa(anotacoes map[any]any) int {
	switch contagem := anotacoes[anotacaoContagemEntregas].(type) {
	case uint32:
		return int(contagem) + 1
	case uint64:
		return int(contagem) + 1
	case int64:
		return int(contagem) + 1
	case int32:
		return int(contagem) + 1
	default:
		return 1
	}
}

func esperar(contexto context.Context, duracao time.Duration) {
	temporizador := time.NewTimer(duracao)
	defer temporizador.Stop()
	select {
	case <-contexto.Done():
	case <-temporizador.C:
	}
}
