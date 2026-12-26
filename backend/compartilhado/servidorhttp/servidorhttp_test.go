package servidorhttp

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRegistrarRequisicoes(t *testing.T) {
	var saidaLog bytes.Buffer
	registrador := slog.New(slog.NewJSONHandler(&saidaLog, nil))
	manipulador := RegistrarRequisicoes(registrador, http.HandlerFunc(func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		escritorResposta.WriteHeader(http.StatusTeapot)
	}))

	requisicao := httptest.NewRequest(http.MethodGet, "/api/videos/123/arquivo?token=segredo-do-link", nil)
	requisicao.Header.Set("Authorization", "Bearer token-secreto")
	manipulador.ServeHTTP(httptest.NewRecorder(), requisicao)
	registro := saidaLog.String()

	t.Run("deve registrar metodo, caminho e status da resposta", func(t *testing.T) {
		for _, trechoEsperado := range []string{`"metodo":"GET"`, `"caminho":"/api/videos/123/arquivo"`, `"status":418`} {
			if !strings.Contains(registro, trechoEsperado) {
				t.Fatalf("o log nao contem %s: %s", trechoEsperado, registro)
			}
		}
	})

	t.Run("nao deve registrar a query string nem o cabecalho Authorization", func(t *testing.T) {
		for _, segredo := range []string{"segredo-do-link", "token-secreto"} {
			if strings.Contains(registro, segredo) {
				t.Fatalf("o log vazou %s: %s", segredo, registro)
			}
		}
	})
}

func TestRegistrarSondas(t *testing.T) {
	t.Run("deve registrar a rota de saude so no nivel debug", func(t *testing.T) {
		var saidaLog bytes.Buffer
		registrador := slog.New(slog.NewJSONHandler(&saidaLog, nil))
		manipulador := RegistrarRequisicoes(registrador, http.NotFoundHandler())
		manipulador.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/saude", nil))
		if saidaLog.Len() != 0 {
			t.Fatalf("a sonda apareceu no nivel info: %s", saidaLog.String())
		}
	})
}

func TestExecutarAteEncerramento(t *testing.T) {
	t.Run("deve encerrar sem erro quando o contexto e cancelado", func(t *testing.T) {
		registrador := slog.New(slog.DiscardHandler)
		servidor := NovoServidor(Configuracao{Endereco: "127.0.0.1:0"}, http.NotFoundHandler(), registrador)
		contexto, cancelar := context.WithCancel(context.Background())
		resultado := make(chan error, 1)
		go func() { resultado <- ExecutarAteEncerramento(contexto, servidor, tempoMaximoEsperaTeste) }()
		cancelar()
		select {
		case erro := <-resultado:
			if erro != nil {
				t.Fatalf("esperava encerramento sem erro, recebeu %v", erro)
			}
		case <-time.After(tempoMaximoEsperaTeste):
			t.Fatal("o servidor nao encerrou")
		}
	})

	t.Run("deve esperar a requisicao em andamento terminar antes de encerrar", func(t *testing.T) {
		requisicaoComecou := make(chan struct{})
		manipuladorLento := http.HandlerFunc(func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
			close(requisicaoComecou)
			time.Sleep(duracaoRequisicaoLenta)
			escritorResposta.WriteHeader(http.StatusOK)
		})
		ouvinte, erro := net.Listen("tcp", "127.0.0.1:0")
		if erro != nil {
			t.Fatalf("abrir porta: %v", erro)
		}
		servidor := NovoServidor(Configuracao{}, manipuladorLento, slog.New(slog.DiscardHandler))
		contexto, cancelar := context.WithCancel(context.Background())
		resultadoServidor := make(chan error, 1)
		go func() {
			resultadoServidor <- atenderAteEncerramento(contexto, servidor, ouvinte, tempoMaximoEsperaTeste)
		}()

		resultadoRequisicao := make(chan resultadoChamada, 1)
		go func() { resultadoRequisicao <- chamar("http://" + ouvinte.Addr().String()) }()
		<-requisicaoComecou
		cancelar()

		chamada := <-resultadoRequisicao
		if chamada.erro != nil || chamada.codigoStatus != http.StatusOK {
			t.Fatalf("a requisicao em andamento foi cortada: status %d, erro %v", chamada.codigoStatus, chamada.erro)
		}
		if erro := <-resultadoServidor; erro != nil {
			t.Fatalf("esperava encerramento sem erro, recebeu %v", erro)
		}
	})
}

const (
	tempoMaximoEsperaTeste = 5 * time.Second
	// Longa o bastante para o cancelamento chegar com a requisicao ainda em andamento.
	duracaoRequisicaoLenta = 300 * time.Millisecond
)

type resultadoChamada struct {
	codigoStatus int
	erro         error
}

func chamar(endereco string) resultadoChamada {
	resposta, erro := http.Get(endereco)
	if erro != nil {
		return resultadoChamada{erro: erro}
	}
	if erro := resposta.Body.Close(); erro != nil {
		return resultadoChamada{erro: erro}
	}
	return resultadoChamada{codigoStatus: resposta.StatusCode}
}
