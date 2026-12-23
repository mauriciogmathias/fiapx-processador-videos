package repositoriopostgres

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
)

func TestRegistrarMetricas(t *testing.T) {
	banco := abrirBancoMigrado(t)
	registroMetricas := metricas.NovoRegistro()
	RegistrarMetricas(registroMetricas, banco)
	coletar := func() string {
		gravador := httptest.NewRecorder()
		registroMetricas.NovoManipulador(slog.New(slog.DiscardHandler))(gravador, httptest.NewRequest(http.MethodGet, "/metricas", nil))
		return gravador.Body.String()
	}
	conferir := func(t *testing.T, linhasEsperadas ...string) {
		t.Helper()
		texto := coletar()
		for _, linha := range linhasEsperadas {
			if !strings.Contains(texto, linha+"\n") {
				t.Fatalf("falta %q em:\n%s", linha, texto)
			}
		}
	}

	t.Run("deve mostrar zero em todos os status sem nenhum video", func(t *testing.T) {
		conferir(t, `fiapx_videos{status="RECEBIDO"} 0`, `fiapx_videos{status="PROCESSANDO"} 0`, `fiapx_videos{status="CONCLUIDO"} 0`,
			`fiapx_videos{status="ERRO"} 0`, "fiapx_eventos_pendentes 0")
	})

	t.Run("deve contar o video recebido e o evento ainda nao publicado (RF05)", func(t *testing.T) {
		video := novoVideoTeste(novoDonoTeste("maria"), momentoBaseTeste)
		if erro := NovoRepositorioVideosPostgres(banco).RegistrarRecebido(context.Background(), video, novoEventoTeste(eventos.TipoVideoEnviado)); erro != nil {
			t.Fatal(erro)
		}
		conferir(t, `fiapx_videos{status="RECEBIDO"} 1`, `fiapx_videos{status="CONCLUIDO"} 0`, "fiapx_eventos_pendentes 1")
	})
}
