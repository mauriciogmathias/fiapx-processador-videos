package mensageria

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// iniciarBrokerQueTrava repassa tudo ao RabbitMQ dos testes ate ver o gatilho; dali em diante, as
// respostas do broker nao chegam mais ao cliente.
func iniciarBrokerQueTrava(t *testing.T, gatilho []byte) (urlConexao string) {
	t.Helper()
	enderecoBroker, erro := url.Parse(os.Getenv(variavelUrlRabbitMqTestes))
	if erro != nil {
		t.Fatalf("ler a URL do RabbitMQ: %v", erro)
	}
	ouvinte, erro := net.Listen("tcp", "127.0.0.1:0")
	if erro != nil {
		t.Fatalf("abrir o ouvinte: %v", erro)
	}
	conexaoBroker, erro := net.Dial("tcp", enderecoBroker.Host)
	if erro != nil {
		t.Fatalf("conectar ao RabbitMQ: %v", erro)
	}
	t.Cleanup(func() {
		if erro := errors.Join(ouvinte.Close(), conexaoBroker.Close()); erro != nil {
			t.Errorf("fechar o broker que trava: %v", erro)
		}
	})
	go func() {
		conexaoCliente, erro := ouvinte.Accept()
		if erro != nil {
			return
		}
		var travado atomic.Bool
		go repassar(conexaoCliente, conexaoBroker, func([]byte) bool { return !travado.Load() })
		repassar(conexaoBroker, conexaoCliente, func(trecho []byte) bool {
			if bytes.Contains(trecho, gatilho) {
				travado.Store(true)
			}
			return !travado.Load()
		})
	}()
	enderecoBroker.Host = ouvinte.Addr().String()
	return enderecoBroker.String()
}

// repassar le a origem ate ela fechar e descarta os trechos que deveRepassar recusa.
func repassar(destino io.Writer, origem io.Reader, deveRepassar func(trecho []byte) bool) {
	memoria := make([]byte, 64*1024)
	for {
		quantidadeLida, erroLeitura := origem.Read(memoria)
		if trecho := memoria[:quantidadeLida]; quantidadeLida > 0 && deveRepassar(trecho) {
			if _, erro := destino.Write(trecho); erro != nil {
				return
			}
		}
		if erroLeitura != nil {
			return
		}
	}
}

func TestPublicadorAvulso(t *testing.T) {
	mensagem := Mensagem{Identificador: "id-avulsa", ChaveRoteamento: chaveRoteamentoTeste, Corpo: []byte("avulsa")}

	t.Run("deve entregar cada mensagem a fila com uma conexao propria", func(t *testing.T) {
		topologia := prepararTopologiaTeste(t)
		avulso := NovoPublicadorAvulso(os.Getenv(variavelUrlRabbitMqTestes), topologia.exchange, slog.New(slog.DiscardHandler))
		for range 2 {
			if erro := avulso.Publicar(context.Background(), mensagem); erro != nil {
				t.Fatalf("publicar: %v", erro)
			}
		}
		registro := &registroEntregas{}
		topologia.consumirAte(t, registro.tratarCom(Aceitar), func() bool { return len(registro.copiar()) == 2 })
		if corpo := string(registro.copiar()[0].Corpo); corpo != "avulsa" {
			t.Fatalf("corpo inesperado: %s", corpo)
		}
	})

	t.Run("deve falhar quando a mensagem nao chega a nenhuma fila", func(t *testing.T) {
		topologia := prepararTopologiaTeste(t)
		avulso := NovoPublicadorAvulso(os.Getenv(variavelUrlRabbitMqTestes), topologia.exchange, slog.New(slog.DiscardHandler))
		semRota := mensagem
		semRota.ChaveRoteamento = "sem.rota"
		if erro := avulso.Publicar(context.Background(), semRota); !errors.Is(erro, ErroMensagemNaoRoteada) {
			t.Fatalf("esperava ErroMensagemNaoRoteada, recebeu %v", erro)
		}
	})

	t.Run("deve devolver o erro no prazo quando o RabbitMQ trava no meio da publicacao", func(t *testing.T) {
		topologia := prepararTopologiaTeste(t)
		urlConexao := iniciarBrokerQueTrava(t, mensagem.Corpo)
		contexto, cancelar := context.WithTimeout(context.Background(), time.Second)
		defer cancelar()
		inicio := time.Now()
		erro := NovoPublicadorAvulso(urlConexao, topologia.exchange, slog.New(slog.DiscardHandler)).Publicar(contexto, mensagem)
		if duracao := time.Since(inicio); !errors.Is(erro, context.DeadlineExceeded) || duracao > time.Second+2*tempoMaximoFechamentoAvulso {
			t.Fatalf("erro=%v duracao=%s", erro, duracao)
		}
	})

	t.Run("deve falhar logo quando o RabbitMQ esta fora do ar", func(t *testing.T) {
		contexto, cancelar := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancelar()
		inicio := time.Now()
		erro := NovoPublicadorAvulso("amqp://127.0.0.1:1", ExchangeEventos, slog.New(slog.DiscardHandler)).Publicar(contexto, mensagem)
		if erro == nil || time.Since(inicio) > 3*time.Second {
			t.Fatalf("erro=%v duracao=%s", erro, time.Since(inicio))
		}
	})
}
