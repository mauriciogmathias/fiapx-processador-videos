// Package mensageria conecta os servicos ao RabbitMQ pelo AMQP 1.0 com o cliente oficial
// rabbitmq-amqp-go-client (ADR 0018). O cliente fica isolado aqui, atras de tipos proprios.
package mensageria

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"time"

	"github.com/rabbitmq/rabbitmq-amqp-go-client/pkg/rabbitmqamqp"
)

var ErroConexaoIndisponivel = errors.New("a conexao com o RabbitMQ nao esta aberta")

// ExchangeEventos recebe todos os eventos (docs/contratos/eventos.md).
const ExchangeEventos = "fiapx.eventos"

// A reconexao dobra a espera a cada tentativa, ate o teto de 1 minuto do cliente: 30 tentativas
// cobrem cerca de 25 minutos de RabbitMQ fora do ar antes de o servico desistir e ser reiniciado.
const (
	esperaInicialReconexao        = 2 * time.Second
	tentativasMaximasReconexao    = 30
	capacidadeAvisosMudancaEstado = 16
)

type Configuracao struct {
	Endereco string
	Usuario  string
	Senha    string
}

func MontarUrlConexao(configuracao Configuracao) string {
	return (&url.URL{
		Scheme: "amqp",
		User:   url.UserPassword(configuracao.Usuario, configuracao.Senha),
		Host:   configuracao.Endereco,
	}).String()
}

// Conexao reconecta sozinha e recria publicadores e consumidores. Se desistir, avisa por
// AguardarPerdaDefinitiva, e o servico encerra para o orquestrador reinicia-lo.
type Conexao struct {
	conexao         *rabbitmqamqp.AmqpConnection
	perdaDefinitiva chan error
	registrador     *slog.Logger
}

func Conectar(contexto context.Context, urlConexao string, registrador *slog.Logger) (*Conexao, error) {
	rabbitmqamqp.SetSlogHandler(registrador.Handler())
	conexaoAmqp, erro := rabbitmqamqp.Dial(contexto, urlConexao, &rabbitmqamqp.AmqpConnOptions{
		RecoveryConfiguration: &rabbitmqamqp.RecoveryConfiguration{
			ActiveRecovery:           true,
			BackOffReconnectInterval: esperaInicialReconexao,
			MaxReconnectAttempts:     tentativasMaximasReconexao,
		},
	})
	if erro != nil {
		return nil, fmt.Errorf("conectar ao RabbitMQ: %w", erro)
	}
	conexao := &Conexao{conexao: conexaoAmqp, perdaDefinitiva: make(chan error, 1), registrador: registrador}
	mudancasEstado := make(chan *rabbitmqamqp.StateChanged, capacidadeAvisosMudancaEstado)
	conexaoAmqp.NotifyStatusChange(mudancasEstado)
	go conexao.acompanharEstado(mudancasEstado)
	return conexao, nil
}

// acompanharEstado le todos os avisos ate o fim do processo: o cliente envia cada aviso
// segurando uma trava, e um canal cheio travaria a conexao, inclusive no encerramento.
func (conexao *Conexao) acompanharEstado(mudancasEstado <-chan *rabbitmqamqp.StateChanged) {
	for mudanca := range mudancasEstado {
		conexao.registrador.Info("estado da conexao com o RabbitMQ mudou", "mudanca", mudanca.String())
		estadoFechado, fechada := mudanca.To.(*rabbitmqamqp.StateClosed)
		if !fechada || !desistiuDeReconectar(estadoFechado.GetError()) {
			continue
		}
		select {
		case conexao.perdaDefinitiva <- estadoFechado.GetError():
		default:
		}
	}
}

// desistiuDeReconectar separa a desistencia das quedas comuns: o cliente tambem marca a conexao
// como fechada, com o erro da queda, logo antes de cada reconexao.
func desistiuDeReconectar(erro error) bool {
	return errors.Is(erro, rabbitmqamqp.ErrMaxReconnectAttemptsReached)
}

// PingContext diz se a conexao esta aberta agora. Durante a reconexao ela conta como indisponivel.
func (conexao *Conexao) PingContext(context.Context) error {
	if _, aberta := conexao.conexao.State().(*rabbitmqamqp.StateOpen); !aberta {
		return ErroConexaoIndisponivel
	}
	return nil
}

// AguardarPerdaDefinitiva bloqueia ate a conexao desistir de reconectar, devolvendo o motivo, ou
// ate o contexto acabar, devolvendo nil.
func (conexao *Conexao) AguardarPerdaDefinitiva(contexto context.Context) error {
	select {
	case <-contexto.Done():
		return nil
	case erro := <-conexao.perdaDefinitiva:
		return fmt.Errorf("conexao com o RabbitMQ perdida: %w", erro)
	}
}

func (conexao *Conexao) Fechar(contexto context.Context) error {
	if erro := conexao.conexao.Close(contexto); erro != nil {
		return fmt.Errorf("fechar a conexao com o RabbitMQ: %w", erro)
	}
	return nil
}
