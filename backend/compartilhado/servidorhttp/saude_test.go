package servidorhttp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/respostahttp"
)

type verificadorFalso struct {
	erroDevolvido error
}

func (verificador verificadorFalso) PingContext(contexto context.Context) error {
	return verificador.erroDevolvido
}

func TestNovoManipuladorSaude(t *testing.T) {
	escritor := respostahttp.NovoEscritor(slog.New(slog.DiscardHandler))
	casos := []struct {
		nome            string
		erroDependencia error
		statusEsperado  int
		corpoEsperado   string
	}{
		{"deve responder disponivel com a dependencia respondendo", nil, http.StatusOK, `{"situacao":"disponivel"}`},
		{"deve responder indisponivel sem a dependencia", errors.New("banco fora do ar"), http.StatusServiceUnavailable, `{"situacao":"indisponivel"}`},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			gravador := httptest.NewRecorder()
			manipulador := NovoManipuladorSaude(verificadorFalso{erroDevolvido: caso.erroDependencia}, escritor)
			manipulador(gravador, httptest.NewRequest(http.MethodGet, "/saude", nil))
			if gravador.Code != caso.statusEsperado || gravador.Body.String() != caso.corpoEsperado {
				t.Fatalf("resposta inesperada: %d %s", gravador.Code, gravador.Body.String())
			}
		})
	}
}
