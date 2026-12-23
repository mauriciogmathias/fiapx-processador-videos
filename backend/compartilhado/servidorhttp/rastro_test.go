package servidorhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento/rastreamentoteste"
)

func TestRastrearRequisicoes(t *testing.T) {
	roteador := http.NewServeMux()
	roteador.HandleFunc("GET /api/videos", func(escritorResposta http.ResponseWriter, requisicao *http.Request) {})
	roteador.HandleFunc("POST /api/videos/{idVideo}", func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		escritorResposta.WriteHeader(http.StatusAccepted)
	})
	roteador.HandleFunc("POST /falha", func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		escritorResposta.WriteHeader(http.StatusInternalServerError)
	})
	rastrear := func(t *testing.T, metodo string, caminho string) []rastreamentoteste.Trecho {
		t.Helper()
		gravador := rastreamentoteste.GravarTrechos(t)
		requisicao := httptest.NewRequest(metodo, caminho, nil)
		requisicao.Header.Set("traceparent", "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01")
		RastrearRequisicoes(roteador).ServeHTTP(httptest.NewRecorder(), requisicao)
		return gravador.Encerrados()
	}

	t.Run("deve abrir um rastro novo com a rota e o status, ignorando o rastro do cliente", func(t *testing.T) {
		trechos := rastrear(t, http.MethodPost, "/api/videos/123?token=segredo")
		if len(trechos) != 1 || trechos[0].Nome != "POST /api/videos/{idVideo}" || trechos[0].Atributos["status"] != "202" || trechos[0].Falhou {
			t.Fatalf("trechos inesperados: %+v", trechos)
		}
		if trechos[0].IdentificadorPai != "" || trechos[0].IdentificadorRastro == "0af7651916cd43dd8448eb211c80319c" {
			t.Fatalf("aceitou o rastro do cliente: %+v", trechos[0])
		}
	})
	t.Run("deve marcar a falha do servico, e nao a do cliente", func(t *testing.T) {
		if trechos := rastrear(t, http.MethodPost, "/falha"); len(trechos) != 1 || !trechos[0].Falhou {
			t.Fatalf("esperava a falha: %+v", trechos)
		}
		if trechos := rastrear(t, http.MethodPost, "/desconhecida"); len(trechos) != 1 || trechos[0].Falhou || trechos[0].Nome != rotaNaoIdentificada {
			t.Fatalf("o 404 nao e falha do servico: %+v", trechos)
		}
	})
	t.Run("nao deve rastrear as consultas, que a pagina repete", func(t *testing.T) {
		if trechos := rastrear(t, http.MethodGet, "/api/videos"); len(trechos) != 0 {
			t.Fatalf("trechos inesperados: %+v", trechos)
		}
	})
}
