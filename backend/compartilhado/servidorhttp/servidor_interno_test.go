package servidorhttp

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
)

func TestNovoServidorInterno(t *testing.T) {
	registroMetricas := metricas.NovoRegistro()
	registroMetricas.NovoContador("fiapx_teste_total", "Teste.").Incrementar(nil)
	servidor := NovoServidorInterno("8080", verificadorFalso{}, registroMetricas, slog.New(slog.DiscardHandler))
	casos := []struct {
		nome, caminho, trechoEsperado string
		statusEsperado                int
	}{
		{"deve responder a saude", "/saude", "disponivel", http.StatusOK},
		{"deve entregar as metricas", "/metricas", "fiapx_teste_total 1", http.StatusOK},
		{"nao deve ter outras rotas", "/api/videos", "not found", http.StatusNotFound},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			gravador := httptest.NewRecorder()
			servidor.Handler.ServeHTTP(gravador, httptest.NewRequest(http.MethodGet, caso.caminho, nil))
			if gravador.Code != caso.statusEsperado || !strings.Contains(gravador.Body.String(), caso.trechoEsperado) {
				t.Fatalf("resposta inesperada: %d %s", gravador.Code, gravador.Body.String())
			}
		})
	}
}
