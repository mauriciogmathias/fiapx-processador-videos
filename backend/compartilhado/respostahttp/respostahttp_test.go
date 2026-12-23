package respostahttp

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEscreverErro(t *testing.T) {
	escritor := NovoEscritor(slog.New(slog.DiscardHandler))

	t.Run("deve escrever o corpo de erro do contrato com status e tipo JSON", func(t *testing.T) {
		gravador := httptest.NewRecorder()
		escritor.EscreverErro(gravador, http.StatusConflict, "NOME_USUARIO_EM_USO", "Este nome de usuário já está em uso.")
		if gravador.Code != http.StatusConflict {
			t.Fatalf("status inesperado: %d", gravador.Code)
		}
		if tipo := gravador.Header().Get("Content-Type"); tipo != "application/json; charset=utf-8" {
			t.Fatalf("tipo inesperado: %s", tipo)
		}
		corpoEsperado := `{"codigo":"NOME_USUARIO_EM_USO","mensagem":"Este nome de usuário já está em uso."}`
		if gravador.Body.String() != corpoEsperado {
			t.Fatalf("corpo inesperado: %s", gravador.Body.String())
		}
	})

	t.Run("nao deve expor a causa de um erro interno ao cliente", func(t *testing.T) {
		gravador := httptest.NewRecorder()
		requisicao := httptest.NewRequest(http.MethodPost, "/api/autenticacao/login", nil)
		escritor.EscreverErroInterno(gravador, requisicao, errors.New("senha do banco: abc123"))
		if gravador.Code != http.StatusInternalServerError {
			t.Fatalf("status inesperado: %d", gravador.Code)
		}
		corpoEsperado := `{"codigo":"ERRO_INTERNO","mensagem":"Ocorreu um erro inesperado. Tente novamente em instantes."}`
		if gravador.Body.String() != corpoEsperado {
			t.Fatalf("corpo inesperado: %s", gravador.Body.String())
		}
	})
}

func TestEscreverErroIndisponivel(t *testing.T) {
	t.Run("deve responder 503 e deixar a causa so no log", func(t *testing.T) {
		var log bytes.Buffer
		gravador := httptest.NewRecorder()
		NovoEscritor(slog.New(slog.NewTextHandler(&log, nil))).EscreverErroIndisponivel(gravador, httptest.NewRequest(http.MethodPost, "/rota", nil), "ENVIO_INDISPONIVEL", "Tente de novo.", errors.New("fila fora do ar"))
		if gravador.Code != http.StatusServiceUnavailable || gravador.Body.String() != `{"codigo":"ENVIO_INDISPONIVEL","mensagem":"Tente de novo."}` {
			t.Fatalf("resposta inesperada: %d %s", gravador.Code, gravador.Body.String())
		}
		if !strings.Contains(log.String(), "fila fora do ar") {
			t.Fatalf("o log devia ter a causa: %s", log.String())
		}
	})
}

func TestResponderRotaInexistente(t *testing.T) {
	t.Run("deve responder 404 no formato de erro comum", func(t *testing.T) {
		gravador := httptest.NewRecorder()
		escritor := NovoEscritor(slog.New(slog.DiscardHandler))
		escritor.ResponderRotaInexistente(gravador, httptest.NewRequest(http.MethodGet, "/rota/que/nao/existe", nil))
		corpoEsperado := `{"codigo":"NAO_ENCONTRADO","mensagem":"Rota não encontrada."}`
		if gravador.Code != http.StatusNotFound || gravador.Body.String() != corpoEsperado {
			t.Fatalf("resposta inesperada: %d %s", gravador.Code, gravador.Body.String())
		}
	})
}

type leitorQueFalha struct{}

func (leitorQueFalha) Read([]byte) (int, error) {
	return 0, errors.New("conexao com o armazenamento caiu")
}

type conteudoQueFalhaAoFechar struct{ io.Reader }

// conteudoRastreado conta o que foi lido e avisa quando e fechado.
type conteudoRastreado struct {
	io.Reader
	bytesLidos int
	fechado    bool
}

func (conteudo *conteudoRastreado) Read(destino []byte) (int, error) {
	quantidade, erro := conteudo.Reader.Read(destino)
	conteudo.bytesLidos += quantidade
	return quantidade, erro
}

func (conteudo *conteudoRastreado) Close() error {
	conteudo.fechado = true
	return nil
}

func (conteudoQueFalhaAoFechar) Close() error { return errors.New("falha ao fechar") }

func TestTransmitirConteudo(t *testing.T) {
	requisicao := httptest.NewRequest(http.MethodGet, "/api/videos/1/arquivo", nil)

	t.Run("deve responder 200 com o conteudo inteiro", func(t *testing.T) {
		gravador := httptest.NewRecorder()
		NovoEscritor(slog.New(slog.DiscardHandler)).TransmitirConteudo(gravador, requisicao, io.NopCloser(strings.NewReader("zip")))
		if gravador.Code != http.StatusOK || gravador.Body.String() != "zip" {
			t.Fatalf("status=%d corpo=%q", gravador.Code, gravador.Body.String())
		}
	})

	t.Run("deve registrar no log a falha no meio da transmissao, sem o token da URL", func(t *testing.T) {
		var log bytes.Buffer
		requisicaoComToken := httptest.NewRequest(http.MethodGet, "/api/videos/1/arquivo?token=segredo", nil)
		NovoEscritor(slog.New(slog.NewTextHandler(&log, nil))).TransmitirConteudo(httptest.NewRecorder(), requisicaoComToken, io.NopCloser(io.MultiReader(strings.NewReader("parte"), leitorQueFalha{})))
		if !strings.Contains(log.String(), "conexao com o armazenamento caiu") || strings.Contains(log.String(), "segredo") {
			t.Fatalf("log inesperado: %s", log.String())
		}
	})

	t.Run("deve responder ao HEAD so com o status, sem ler o conteudo, e fecha-lo", func(t *testing.T) {
		gravador := httptest.NewRecorder()
		conteudo := &conteudoRastreado{Reader: strings.NewReader("zip")}
		NovoEscritor(slog.New(slog.DiscardHandler)).TransmitirConteudo(gravador, httptest.NewRequest(http.MethodHead, "/api/videos/1/arquivo", nil), conteudo)
		if gravador.Code != http.StatusOK || gravador.Body.Len() != 0 || conteudo.bytesLidos != 0 || !conteudo.fechado {
			t.Fatalf("status=%d corpo=%q lidos=%d fechado=%v", gravador.Code, gravador.Body.String(), conteudo.bytesLidos, conteudo.fechado)
		}
	})

	t.Run("deve registrar no log a falha ao fechar o conteudo", func(t *testing.T) {
		var log bytes.Buffer
		NovoEscritor(slog.New(slog.NewTextHandler(&log, nil))).TransmitirConteudo(httptest.NewRecorder(), requisicao, conteudoQueFalhaAoFechar{strings.NewReader("zip")})
		if !strings.Contains(log.String(), "falha ao fechar") {
			t.Fatalf("log inesperado: %s", log.String())
		}
	})
}
