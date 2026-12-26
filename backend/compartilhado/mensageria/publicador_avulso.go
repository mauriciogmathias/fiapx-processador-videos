package mensageria

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/rabbitmq/rabbitmq-amqp-go-client/pkg/rabbitmqamqp"
)

// Sem prazo, o fechamento espera ate 60 s por um broker que parou de responder.
const tempoMaximoFechamentoAvulso = 2 * time.Second

// PublicadorAvulso abre uma conexao a cada publicacao e a fecha em seguida. Serve a quem publica
// raramente e precisa continuar no ar sem o RabbitMQ, como o servico de autenticacao.
type PublicadorAvulso struct {
	urlConexao  string
	exchange    string
	registrador *slog.Logger
}

func NovoPublicadorAvulso(urlConexao string, exchange string, registrador *slog.Logger) *PublicadorAvulso {
	rabbitmqamqp.SetSlogHandler(registrador.Handler())
	return &PublicadorAvulso{urlConexao: urlConexao, exchange: exchange, registrador: registrador}
}

// Publicar so devolve nil depois de o broker aceitar a mensagem. O contexto deve limitar a espera so
// por prazo: cancelado no meio da abertura, a biblioteca deixa a conexao aberta no broker.
func (avulso *PublicadorAvulso) Publicar(contexto context.Context, mensagem Mensagem) error {
	// Sem reconexao automatica: a conexao dura uma unica mensagem.
	conexaoAmqp, erro := rabbitmqamqp.Dial(contexto, avulso.urlConexao, &rabbitmqamqp.AmqpConnOptions{
		RecoveryConfiguration: &rabbitmqamqp.RecoveryConfiguration{ActiveRecovery: false},
	})
	if erro != nil {
		return fmt.Errorf("conectar ao RabbitMQ: %w", erro)
	}
	conexao := &Conexao{conexao: conexaoAmqp, registrador: avulso.registrador}
	defer func() {
		contextoFechamento, cancelar := context.WithTimeout(context.WithoutCancel(contexto), tempoMaximoFechamentoAvulso)
		defer cancelar()
		// O resultado da publicacao ja e conhecido: uma falha ao fechar nao pode muda-lo.
		if erro := conexao.Fechar(contextoFechamento); erro != nil {
			avulso.registrador.WarnContext(contexto, "falha ao fechar a conexao avulsa com o RabbitMQ", "erro", erro)
		}
	}()
	publicador, erro := conexao.NovoPublicador(contexto, avulso.exchange)
	if erro != nil {
		return erro
	}
	return publicador.Publicar(contexto, mensagem)
}
