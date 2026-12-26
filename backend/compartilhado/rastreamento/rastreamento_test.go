package rastreamento_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento/rastreamentoteste"
)

// Bem acima dos 2 s do encerramento, para uma maquina lenta nao falhar, e bem abaixo do minuto em que a
// biblioteca repetiria o envio.
const tempoMaximoSemColetor = 5 * time.Second

func restaurarProvedor(t *testing.T) {
	t.Helper()
	provedorAnterior := otel.GetTracerProvider()
	t.Cleanup(func() { otel.SetTracerProvider(provedorAnterior) })
}

func TestIniciar(t *testing.T) {
	t.Run("deve enviar os trechos ao coletor ao encerrar, com o nome do servico", func(t *testing.T) {
		restaurarProvedor(t)
		type envio struct{ caminho, corpo string }
		recebidos := make(chan envio, 1)
		coletor := httptest.NewServer(http.HandlerFunc(func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
			corpo, erro := io.ReadAll(requisicao.Body)
			if erro != nil {
				t.Errorf("ler o envio: %v", erro)
			}
			recebidos <- envio{requisicao.URL.Path, string(corpo)}
		}))
		defer coletor.Close()
		encerrar, erro := rastreamento.Iniciar(context.Background(), coletor.URL, "servico-teste", slog.New(slog.DiscardHandler))
		if erro != nil {
			t.Fatalf("iniciar: %v", erro)
		}
		_, trecho := rastreamento.IniciarTrecho(context.Background(), rastreamento.Interno, "etapa de teste", nil)
		trecho.Encerrar(false, nil)
		encerrar()
		select {
		case recebido := <-recebidos:
			if recebido.caminho != "/v1/traces" || !strings.Contains(recebido.corpo, "servico-teste") || !strings.Contains(recebido.corpo, "etapa de teste") {
				t.Fatalf("envio inesperado: %q", recebido)
			}
		default:
			t.Fatal("o coletor nao recebeu nada")
		}
	})

	coletorForaDoAr := httptest.NewServer(http.NotFoundHandler())
	coletorForaDoAr.Close()
	liberarColetor := make(chan struct{})
	coletorTravado := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-liberarColetor }))
	t.Cleanup(func() {
		close(liberarColetor)
		coletorTravado.Close()
	})
	for situacao, enderecoColetor := range map[string]string{"esta fora do ar": coletorForaDoAr.URL, "aceita a conexao e nao responde": coletorTravado.URL} {
		t.Run("deve seguir sem travar e so avisar no log quando o coletor "+situacao, func(t *testing.T) {
			conferirServicoSemColetor(t, enderecoColetor)
		})
	}

	t.Run("deve funcionar sem gravar nada com o endereco vazio", func(t *testing.T) {
		encerrar, erro := rastreamento.Iniciar(context.Background(), "", "servico-teste", slog.New(slog.DiscardHandler))
		if erro != nil {
			t.Fatalf("iniciar: %v", erro)
		}
		contexto, trecho := rastreamento.IniciarTrecho(context.Background(), rastreamento.Interno, "etapa de teste", nil)
		trecho.Encerrar(true, nil)
		encerrar()
		if contextoRastro := rastreamento.LerContextoRastro(contexto); contextoRastro != "" {
			t.Fatalf("nao deveria haver rastro: %q", contextoRastro)
		}
	})
}

func conferirServicoSemColetor(t *testing.T, enderecoColetor string) {
	t.Helper()
	restaurarProvedor(t)
	var log bytes.Buffer
	inicio := time.Now()
	encerrar, erro := rastreamento.Iniciar(context.Background(), enderecoColetor, "servico-teste", slog.New(slog.NewJSONHandler(&log, nil)))
	if erro != nil {
		t.Fatalf("iniciar: %v", erro)
	}
	_, trecho := rastreamento.IniciarTrecho(context.Background(), rastreamento.Interno, "etapa de teste", nil)
	trecho.Encerrar(false, nil)
	encerrar()
	if duracao := time.Since(inicio); duracao > tempoMaximoSemColetor {
		t.Fatalf("o servico ficou preso por %s", duracao)
	}
	if !strings.Contains(log.String(), "rastreamento") {
		t.Fatalf("a perda dos trechos nao foi para o log: %s", log.String())
	}
}

func TestIniciarTrecho(t *testing.T) {
	gravador := rastreamentoteste.GravarTrechos(t)
	contexto, trechoPai := rastreamento.IniciarTrecho(context.Background(), rastreamento.Requisicao, "pedido", nil)
	contextoRastro := rastreamento.LerContextoRastro(contexto)
	// Outro servico so recebe o texto, nunca o contexto.
	contextoOutroServico := rastreamento.ContinuarRastro(context.Background(), contextoRastro)
	contextoConsumo, trechoFilho := rastreamento.IniciarTrecho(contextoOutroServico, rastreamento.Consumo, "consumo", rastreamento.Atributos{"tentativa": "1"})
	rastreamento.AnotarTrechoAtual(contextoConsumo, rastreamento.Atributos{rastreamento.AtributoVideo: "123"})
	trechoFilho.Encerrar(true, rastreamento.Atributos{"resposta": "descartada"})
	trechoPai.Renomear("POST /pedido")
	trechoPai.Encerrar(false, nil)
	trechos := gravador.Encerrados()
	if len(trechos) != 2 {
		t.Fatalf("esperava 2 trechos, recebeu %+v", trechos)
	}
	filho, pai := trechos[0], trechos[1]

	t.Run("deve continuar o mesmo rastro em outro servico", func(t *testing.T) {
		if filho.IdentificadorRastro != pai.IdentificadorRastro || filho.IdentificadorPai != pai.Identificador || pai.IdentificadorPai != "" {
			t.Fatalf("trechos separados: %+v", trechos)
		}
	})
	t.Run("deve guardar o papel, o nome final, a falha e os atributos de cada momento", func(t *testing.T) {
		if pai.Nome != "POST /pedido" || pai.Especie != "server" || pai.Falhou {
			t.Fatalf("pai inesperado: %+v", pai)
		}
		if filho.Especie != "consumer" || !filho.Falhou || filho.Atributos["tentativa"] != "1" || filho.Atributos["idVideo"] != "123" || filho.Atributos["resposta"] != "descartada" {
			t.Fatalf("filho inesperado: %+v", filho)
		}
	})
	t.Run("deve abrir um rastro novo quando o contexto recebido e vazio ou invalido", func(t *testing.T) {
		for _, contextoInvalido := range []string{"", "nao e um rastro"} {
			if contextoRestaurado := rastreamento.ContinuarRastro(context.Background(), contextoInvalido); rastreamento.LerContextoRastro(contextoRestaurado) != "" {
				t.Fatalf("%q nao deveria virar um rastro", contextoInvalido)
			}
		}
	})
}

func TestNovoManipuladorLogs(t *testing.T) {
	gravador := rastreamentoteste.GravarTrechos(t)
	contexto, trecho := rastreamento.IniciarTrecho(context.Background(), rastreamento.Interno, "etapa", nil)
	trecho.Encerrar(false, nil)
	identificadorRastro := gravador.Encerrados()[0].IdentificadorRastro
	var log bytes.Buffer
	registrador := slog.New(rastreamento.NovoManipuladorLogs(slog.NewJSONHandler(&log, nil))).With("servico", "teste")

	t.Run("deve acrescentar o idRastro a linha gravada com contexto", func(t *testing.T) {
		log.Reset()
		registrador.InfoContext(contexto, "com rastro")
		if !strings.Contains(log.String(), `"servico":"teste","idRastro":"`+identificadorRastro+`"`) {
			t.Fatalf("linha inesperada: %s", log.String())
		}
	})
	t.Run("nao deve acrescentar nada fora de um rastro", func(t *testing.T) {
		log.Reset()
		registrador.Info("sem rastro")
		if strings.Contains(log.String(), "idRastro") {
			t.Fatalf("linha inesperada: %s", log.String())
		}
	})
}
