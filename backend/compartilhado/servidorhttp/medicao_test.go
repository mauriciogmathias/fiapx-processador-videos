package servidorhttp

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
)

func TestMedirRequisicoes(t *testing.T) {
	registroMetricas := metricas.NovoRegistro()
	roteador := http.NewServeMux()
	roteador.HandleFunc("GET /api/videos/{idVideo}", func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		escritorResposta.WriteHeader(http.StatusNotFound)
	})
	roteador.HandleFunc("GET /saude", func(escritorResposta http.ResponseWriter, requisicao *http.Request) {})
	manipulador := MedirRequisicoes(registroMetricas, roteador)
	for _, caminho := range []string{"/api/videos/123", "/api/videos/456", "/saude", "/desconhecida"} {
		manipulador.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, caminho, nil))
	}
	gravador := httptest.NewRecorder()
	registroMetricas.NovoManipulador(slog.New(slog.DiscardHandler))(gravador, httptest.NewRequest(http.MethodGet, "/metricas", nil))
	texto := gravador.Body.String()

	t.Run("deve juntar pela rota os pedidos de videos diferentes", func(t *testing.T) {
		if !strings.Contains(texto, `_count{rota="GET /api/videos/{idVideo}",status="404"} 2`) || strings.Contains(texto, "123") {
			t.Fatalf("metricas inesperadas:\n%s", texto)
		}
	})
	t.Run("deve contar a parte o pedido que nao chegou a uma rota", func(t *testing.T) {
		if !strings.Contains(texto, `_count{rota="nao identificada",status="404"} 1`) {
			t.Fatalf("metricas inesperadas:\n%s", texto)
		}
	})
	t.Run("deve contar as respostas por classe, com zero nas que ainda nao ocorreram", func(t *testing.T) {
		for _, linha := range []string{`{classe="2xx"} 0`, `{classe="3xx"} 0`, `{classe="4xx"} 3`, `{classe="5xx"} 0`} {
			if !strings.Contains(texto, "fiapx_http_respostas_total"+linha+"\n") {
				t.Fatalf("falta %q em:\n%s", linha, texto)
			}
		}
	})
	t.Run("nao deve medir as sondas", func(t *testing.T) {
		if strings.Contains(texto, "saude") {
			t.Fatalf("a sonda foi medida:\n%s", texto)
		}
	})
}
