package mensageria

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/rabbitmq/rabbitmq-amqp-go-client/pkg/rabbitmqamqp"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento/rastreamentoteste"
)

const (
	variavelUrlRabbitMqTestes = "URL_RABBITMQ_TESTES"
	tempoMaximoEsperaTeste    = 15 * time.Second
	intervaloVerificacaoTeste = 100 * time.Millisecond
	// Limite 1: a primeira falha marcada gera uma nova entrega, e a segunda manda para as mortas.
	limiteEntregasTeste  = 1
	chaveRoteamentoTeste = "evento.teste"
)

// topologiaTeste imita a dos servicos, com nomes proprios: o teste nao toca nas filas reais.
type topologiaTeste struct {
	conexao    *Conexao
	exchange   string
	fila       string
	filaMortas string
}

func prepararTopologiaTeste(t *testing.T) topologiaTeste {
	t.Helper()
	urlConexao := os.Getenv(variavelUrlRabbitMqTestes)
	if urlConexao == "" {
		t.Skipf("defina %s para rodar os testes de integracao", variavelUrlRabbitMqTestes)
	}
	contexto := context.Background()
	conexao, erro := Conectar(contexto, urlConexao, slog.New(slog.DiscardHandler))
	if erro != nil {
		t.Fatalf("conectar: %v", erro)
	}
	t.Cleanup(func() {
		if erro := conexao.Fechar(contexto); erro != nil {
			t.Errorf("fechar conexao: %v", erro)
		}
	})
	prefixo := "teste." + gerarSufixoAleatorio(t)
	topologia := topologiaTeste{conexao: conexao, exchange: prefixo, fila: prefixo + ".fila", filaMortas: prefixo + ".mortas"}
	gestao := conexao.conexao.Management()
	declaracoes := []func() error{
		func() error {
			_, erro := gestao.DeclareExchange(contexto, &rabbitmqamqp.TopicExchangeSpecification{Name: topologia.exchange})
			return erro
		},
		func() error {
			_, erro := gestao.DeclareExchange(contexto, &rabbitmqamqp.TopicExchangeSpecification{Name: topologia.filaMortas})
			return erro
		},
		func() error {
			_, erro := gestao.DeclareQueue(contexto, &rabbitmqamqp.QuorumQueueSpecification{
				Name: topologia.fila, DeliveryLimit: limiteEntregasTeste, DeadLetterExchange: topologia.filaMortas,
			})
			return erro
		},
		func() error {
			_, erro := gestao.DeclareQueue(contexto, &rabbitmqamqp.QuorumQueueSpecification{Name: topologia.filaMortas})
			return erro
		},
		func() error {
			_, erro := gestao.Bind(contexto, &rabbitmqamqp.ExchangeToQueueBindingSpecification{SourceExchange: topologia.exchange, DestinationQueue: topologia.fila, BindingKey: chaveRoteamentoTeste})
			return erro
		},
		func() error {
			_, erro := gestao.Bind(contexto, &rabbitmqamqp.ExchangeToQueueBindingSpecification{SourceExchange: topologia.filaMortas, DestinationQueue: topologia.filaMortas, BindingKey: "#"})
			return erro
		},
	}
	t.Cleanup(func() { topologia.apagar(t) })
	for _, declarar := range declaracoes {
		if erro := declarar(); erro != nil {
			t.Fatalf("declarar topologia: %v", erro)
		}
	}
	return topologia
}

func (topologia topologiaTeste) apagar(t *testing.T) {
	contexto := context.Background()
	gestao := topologia.conexao.conexao.Management()
	for _, fila := range []string{topologia.fila, topologia.filaMortas} {
		if erro := gestao.DeleteQueue(contexto, fila); erro != nil {
			t.Errorf("apagar fila %s: %v", fila, erro)
		}
	}
	for _, exchange := range []string{topologia.exchange, topologia.filaMortas} {
		if erro := gestao.DeleteExchange(contexto, exchange); erro != nil {
			t.Errorf("apagar exchange %s: %v", exchange, erro)
		}
	}
}

func gerarSufixoAleatorio(t *testing.T) string {
	t.Helper()
	sufixo := make([]byte, 6)
	if _, erro := rand.Read(sufixo); erro != nil {
		t.Fatalf("gerar sufixo: %v", erro)
	}
	return hex.EncodeToString(sufixo)
}

func (topologia topologiaTeste) publicar(t *testing.T, chaveRoteamento string, corpo string) error {
	t.Helper()
	publicador, erro := topologia.conexao.NovoPublicador(context.Background(), topologia.exchange)
	if erro != nil {
		t.Fatalf("criar publicador: %v", erro)
	}
	defer func() {
		if erro := publicador.Fechar(context.Background()); erro != nil {
			t.Errorf("fechar publicador: %v", erro)
		}
	}()
	return publicador.Publicar(context.Background(), Mensagem{Identificador: "id-" + corpo, ChaveRoteamento: chaveRoteamento, Corpo: []byte(corpo)})
}

// consumirAte roda o consumidor com o tratador ate esperarAte ficar verdadeiro.
func (topologia topologiaTeste) consumirAte(t *testing.T, tratar Tratador, esperarAte func() bool) {
	t.Helper()
	contexto, cancelar := context.WithCancel(context.Background())
	resultado := make(chan error, 1)
	go func() { resultado <- topologia.conexao.Consumir(contexto, topologia.fila, 1, tratar) }()
	aguardarCondicao(t, esperarAte)
	cancelar()
	if erro := <-resultado; erro != nil {
		t.Fatalf("consumir: %v", erro)
	}
}

func (topologia topologiaTeste) contarMensagens(t *testing.T, fila string) uint64 {
	t.Helper()
	informacoes, erro := topologia.conexao.conexao.Management().QueueInfo(context.Background(), fila)
	if erro != nil {
		t.Fatalf("consultar fila %s: %v", fila, erro)
	}
	return informacoes.MessageCount()
}

func aguardarCondicao(t *testing.T, condicao func() bool) {
	t.Helper()
	limite := time.Now().Add(tempoMaximoEsperaTeste)
	for !condicao() {
		if time.Now().After(limite) {
			t.Fatal("a condicao esperada nao aconteceu a tempo")
		}
		time.Sleep(intervaloVerificacaoTeste)
	}
}

// registroEntregas guarda o que o tratador recebeu; o consumidor roda em outra goroutine.
type registroEntregas struct {
	trava    sync.Mutex
	entregas []Entrega
}

func (registro *registroEntregas) tratarCom(resposta Resposta) Tratador {
	return func(contexto context.Context, entrega Entrega) Resposta {
		registro.trava.Lock()
		defer registro.trava.Unlock()
		registro.entregas = append(registro.entregas, entrega)
		return resposta
	}
}

func (registro *registroEntregas) copiar() []Entrega {
	registro.trava.Lock()
	defer registro.trava.Unlock()
	return slices.Clone(registro.entregas)
}

func TestPublicarEConsumir(t *testing.T) {
	topologia := prepararTopologiaTeste(t)

	t.Run("deve entregar a mensagem publicada e apaga-la ao aceitar", func(t *testing.T) {
		if erro := topologia.publicar(t, chaveRoteamentoTeste, "aceitar"); erro != nil {
			t.Fatalf("publicar: %v", erro)
		}
		var registro registroEntregas
		topologia.consumirAte(t, registro.tratarCom(Aceitar), func() bool { return len(registro.copiar()) == 1 })
		entrega := registro.copiar()[0]
		if string(entrega.Corpo) != "aceitar" || entrega.NumeroTentativa != 1 {
			t.Fatalf("entrega inesperada: %+v", entrega)
		}
		aguardarCondicao(t, func() bool { return topologia.contarMensagens(t, topologia.fila) == 0 })
	})

	t.Run("deve repetir a mensagem com a tentativa contada e manda-la para as mortas no limite", func(t *testing.T) {
		if erro := topologia.publicar(t, chaveRoteamentoTeste, "repetir"); erro != nil {
			t.Fatalf("publicar: %v", erro)
		}
		var registro registroEntregas
		topologia.consumirAte(t, registro.tratarCom(RepetirComFalha), func() bool {
			return topologia.contarMensagens(t, topologia.filaMortas) == 1
		})
		tentativas := []int{}
		for _, entrega := range registro.copiar() {
			tentativas = append(tentativas, entrega.NumeroTentativa)
		}
		if !slices.Equal(tentativas, []int{1, 2}) {
			t.Fatalf("esperava as tentativas 1 e 2, recebeu %v", tentativas)
		}
		esvaziarFilaMortas(t, topologia)
	})

	t.Run("deve mandar direto para as mortas ao descartar, sem nova entrega", func(t *testing.T) {
		if erro := topologia.publicar(t, chaveRoteamentoTeste, "descartar"); erro != nil {
			t.Fatalf("publicar: %v", erro)
		}
		var registro registroEntregas
		topologia.consumirAte(t, registro.tratarCom(Descartar), func() bool {
			return topologia.contarMensagens(t, topologia.filaMortas) == 1
		})
		if entregas := registro.copiar(); len(entregas) != 1 {
			t.Fatalf("esperava uma unica entrega, recebeu %d", len(entregas))
		}
		esvaziarFilaMortas(t, topologia)
	})

	t.Run("deve tratar como falha a mensagem que nao chega a nenhuma fila", func(t *testing.T) {
		if erro := topologia.publicar(t, "chave.sem.fila", "perdida"); !errors.Is(erro, ErroMensagemNaoRoteada) {
			t.Fatalf("esperava ErroMensagemNaoRoteada, recebeu %v", erro)
		}
	})
}

func TestRastroPelaFila(t *testing.T) {
	topologia := prepararTopologiaTeste(t)
	gravador := rastreamentoteste.GravarTrechos(t)

	t.Run("deve continuar no consumo, em cada tentativa, o rastro de quem publicou", func(t *testing.T) {
		if erro := topologia.publicar(t, chaveRoteamentoTeste, "rastreada"); erro != nil {
			t.Fatalf("publicar: %v", erro)
		}
		topologia.consumirAte(t, func(contexto context.Context, entrega Entrega) Resposta {
			if entrega.NumeroTentativa == 1 {
				return RepetirComFalha
			}
			return Aceitar
		}, func() bool { return len(gravador.Encerrados()) == 3 })
		trechos := gravador.Encerrados()
		publicacao, primeiroConsumo, segundoConsumo := trechos[0], trechos[1], trechos[2]
		if publicacao.Nome != "publicar "+chaveRoteamentoTeste || publicacao.Especie != "producer" || publicacao.Falhou {
			t.Fatalf("publicacao inesperada: %+v", publicacao)
		}
		for indice, consumo := range []rastreamentoteste.Trecho{primeiroConsumo, segundoConsumo} {
			if consumo.IdentificadorPai != publicacao.Identificador || consumo.IdentificadorRastro != publicacao.IdentificadorRastro ||
				consumo.Nome != "consumir "+topologia.fila || consumo.Atributos["tentativa"] != strconv.Itoa(indice+1) {
				t.Fatalf("consumo %d fora do rastro: %+v", indice+1, consumo)
			}
		}
		if !primeiroConsumo.Falhou || primeiroConsumo.Atributos["resposta"] != "repetida com falha" || segundoConsumo.Falhou || segundoConsumo.Atributos["resposta"] != "aceita" {
			t.Fatalf("respostas inesperadas: %+v %+v", primeiroConsumo, segundoConsumo)
		}
	})
}

func esvaziarFilaMortas(t *testing.T, topologia topologiaTeste) {
	t.Helper()
	if _, erro := topologia.conexao.conexao.Management().PurgeQueue(context.Background(), topologia.filaMortas); erro != nil {
		t.Fatalf("esvaziar fila de mortas: %v", erro)
	}
}

func TestPingContext(t *testing.T) {
	t.Run("deve responder com a conexao aberta e falhar depois de fechada", func(t *testing.T) {
		urlConexao := os.Getenv(variavelUrlRabbitMqTestes)
		if urlConexao == "" {
			t.Skipf("defina %s para rodar os testes de integracao", variavelUrlRabbitMqTestes)
		}
		conexao, erro := Conectar(context.Background(), urlConexao, slog.New(slog.DiscardHandler))
		if erro != nil {
			t.Fatalf("conectar: %v", erro)
		}
		if erro := conexao.PingContext(context.Background()); erro != nil {
			t.Errorf("a conexao aberta devia responder: %v", erro)
		}
		if erro := conexao.Fechar(context.Background()); erro != nil {
			t.Fatalf("fechar: %v", erro)
		}
		// O cliente marca a conexao como fechada em segundo plano.
		prazo := time.Now().Add(tempoMaximoEsperaTeste)
		for erro = nil; erro == nil && time.Now().Before(prazo); time.Sleep(intervaloVerificacaoTeste) {
			erro = conexao.PingContext(context.Background())
		}
		if !errors.Is(erro, ErroConexaoIndisponivel) {
			t.Fatalf("esperava ErroConexaoIndisponivel, recebeu %v", erro)
		}
	})
}

func TestAguardarPerdaDefinitiva(t *testing.T) {
	topologia := prepararTopologiaTeste(t)

	t.Run("deve devolver nil quando o contexto acaba com a conexao saudavel", func(t *testing.T) {
		contexto, cancelar := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancelar()
		if erro := topologia.conexao.AguardarPerdaDefinitiva(contexto); erro != nil {
			t.Fatalf("nao esperava erro: %v", erro)
		}
	})
}

func TestDesistiuDeReconectar(t *testing.T) {
	casos := []struct {
		nome     string
		erro     error
		esperado bool
	}{
		{"nao deve tratar uma queda comum como perda definitiva, porque o cliente ainda vai reconectar", errors.New("connection reset by peer"), false},
		{"deve tratar como perda definitiva o fim das tentativas de reconexao", fmt.Errorf("fechada: %w", rabbitmqamqp.ErrMaxReconnectAttemptsReached), true},
		{"nao deve tratar como perda o fechamento pedido pelo proprio servico", nil, false},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			if obtido := desistiuDeReconectar(caso.erro); obtido != caso.esperado {
				t.Fatalf("esperava %v, recebeu %v", caso.esperado, obtido)
			}
		})
	}
}

func TestMontarUrlConexao(t *testing.T) {
	t.Run("deve escapar a senha na URL", func(t *testing.T) {
		urlConexao := MontarUrlConexao(Configuracao{Endereco: "rabbitmq:5672", Usuario: "fiapx", Senha: "s3nh@/x"})
		if urlConexao != "amqp://fiapx:s3nh%40%2Fx@rabbitmq:5672" {
			t.Fatalf("url inesperada: %s", urlConexao)
		}
	})
}
