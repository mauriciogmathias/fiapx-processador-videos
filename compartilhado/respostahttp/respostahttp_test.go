package respostahttp

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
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
