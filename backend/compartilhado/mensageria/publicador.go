package mensageria

import (
	"context"
	"errors"
	"fmt"

	"github.com/rabbitmq/rabbitmq-amqp-go-client/pkg/rabbitmqamqp"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
)

const (
	tipoConteudoJson = "application/json"
	// propriedadeContextoRastro leva o rastro ao servico que consome a mensagem (ADR 0022).
	propriedadeContextoRastro = "traceparent"
)

var (
	// ErroMensagemNaoRoteada e o resultado released: a mensagem nao chegou a nenhuma fila.
	ErroMensagemNaoRoteada = errors.New("a mensagem nao chegou a nenhuma fila")
	ErroMensagemRecusada   = errors.New("o RabbitMQ recusou a mensagem")
)

// Mensagem e publicada com a chave de roteamento igual ao tipo do evento e com o message-id
// igual ao idEvento.
type Mensagem struct {
	Identificador   string
	ChaveRoteamento string
	Corpo           []byte
}

// Publicador so considera publicada a mensagem aceita pelo broker (accepted); released e
// rejected sao falhas, e quem publica tenta de novo (docs/contratos/eventos.md).
type Publicador struct {
	publicador *rabbitmqamqp.Publisher
	exchange   string
}

func (conexao *Conexao) NovoPublicador(contexto context.Context, exchange string) (*Publicador, error) {
	// Sem destino fixo: cada mensagem leva o proprio endereco, com a sua chave de roteamento.
	publicadorAmqp, erro := conexao.conexao.NewPublisher(contexto, nil, nil)
	if erro != nil {
		return nil, fmt.Errorf("criar o publicador: %w", erro)
	}
	return &Publicador{publicador: publicadorAmqp, exchange: exchange}, nil
}

func (publicador *Publicador) Publicar(contexto context.Context, mensagem Mensagem) (erroFinal error) {
	contexto, trecho := rastreamento.IniciarTrecho(contexto, rastreamento.Publicacao, "publicar "+mensagem.ChaveRoteamento, nil)
	defer func() { trecho.Encerrar(erroFinal != nil, nil) }()
	mensagemAmqp, erro := rabbitmqamqp.NewMessageWithAddress(mensagem.Corpo, &rabbitmqamqp.ExchangeAddress{
		Exchange: publicador.exchange,
		Key:      mensagem.ChaveRoteamento,
	})
	if erro != nil {
		return fmt.Errorf("montar o endereco da mensagem: %w", erro)
	}
	tipoConteudo := tipoConteudoJson
	mensagemAmqp.Properties.MessageID = mensagem.Identificador
	mensagemAmqp.Properties.ContentType = &tipoConteudo
	if contextoRastro := rastreamento.LerContextoRastro(contexto); contextoRastro != "" {
		mensagemAmqp.ApplicationProperties = map[string]any{propriedadeContextoRastro: contextoRastro}
	}
	resultado, erro := publicador.publicador.Publish(contexto, mensagemAmqp)
	if erro != nil {
		return fmt.Errorf("publicar %s: %w", mensagem.ChaveRoteamento, erro)
	}
	return interpretarResultado(resultado.Outcome, mensagem.ChaveRoteamento)
}

func interpretarResultado(resultado rabbitmqamqp.DeliveryState, chaveRoteamento string) error {
	switch estado := resultado.(type) {
	case *rabbitmqamqp.StateAccepted:
		return nil
	case *rabbitmqamqp.StateReleased:
		return fmt.Errorf("publicar %s: %w", chaveRoteamento, ErroMensagemNaoRoteada)
	case *rabbitmqamqp.StateRejected:
		return fmt.Errorf("publicar %s: %w: %v", chaveRoteamento, ErroMensagemRecusada, estado.Error)
	default:
		return fmt.Errorf("publicar %s: resultado inesperado %T", chaveRoteamento, resultado)
	}
}

func (publicador *Publicador) Fechar(contexto context.Context) error {
	if erro := publicador.publicador.Close(contexto); erro != nil {
		return fmt.Errorf("fechar o publicador: %w", erro)
	}
	return nil
}
