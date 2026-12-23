package metricas

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func coletar(t *testing.T, registro *Registro) string {
	t.Helper()
	gravador := httptest.NewRecorder()
	registro.NovoManipulador(slog.New(slog.DiscardHandler))(gravador, httptest.NewRequest(http.MethodGet, "/metricas", nil))
	if gravador.Code != http.StatusOK || gravador.Header().Get("Content-Type") != "text/plain; version=0.0.4; charset=utf-8" {
		t.Fatalf("resposta inesperada: %d %v", gravador.Code, gravador.Header())
	}
	return gravador.Body.String()
}

func conferirTexto(t *testing.T, obtido string, esperado string) {
	t.Helper()
	if obtido != esperado {
		t.Fatalf("esperava:\n%s\nrecebeu:\n%s", esperado, obtido)
	}
}

func TestContador(t *testing.T) {
	t.Run("deve mostrar zero antes do primeiro evento e somar por combinacao de rotulos", func(t *testing.T) {
		registro := NovoRegistro()
		contador := registro.NovoContador("fiapx_emails_total", "E-mails.")
		contador.Iniciar(Rotulos{"resultado": "falha"})
		contador.Incrementar(Rotulos{"tipo": "video", "resultado": "enviado"})
		contador.Incrementar(Rotulos{"resultado": "enviado", "tipo": "video"})
		conferirTexto(t, coletar(t, registro), `# HELP fiapx_emails_total E-mails.
# TYPE fiapx_emails_total counter
fiapx_emails_total{resultado="enviado",tipo="video"} 2
fiapx_emails_total{resultado="falha"} 0
`)
	})

	t.Run("deve proteger aspas, barras e quebras de linha no valor do rotulo", func(t *testing.T) {
		registro := NovoRegistro()
		registro.NovoContador("fiapx_teste_total", "Teste.").Incrementar(Rotulos{"rota": "a\"b\\c\nd"})
		if texto := coletar(t, registro); !strings.Contains(texto, `{rota="a\"b\\c\nd"} 1`) {
			t.Fatalf("valor sem protecao:\n%s", texto)
		}
	})

	t.Run("nao deve perder contagens feitas ao mesmo tempo", func(t *testing.T) {
		registro := NovoRegistro()
		contador := registro.NovoContador("fiapx_teste_total", "Teste.")
		var grupo sync.WaitGroup
		for range 50 {
			grupo.Go(func() { contador.Incrementar(nil) })
		}
		grupo.Wait()
		if texto := coletar(t, registro); !strings.Contains(texto, "fiapx_teste_total 50\n") {
			t.Fatalf("contagem perdida:\n%s", texto)
		}
	})
}

func TestMedidor(t *testing.T) {
	t.Run("deve subir e descer", func(t *testing.T) {
		registro := NovoRegistro()
		medidor := registro.NovoMedidor("fiapx_em_andamento", "Em andamento.")
		medidor.Somar(1)
		medidor.Somar(1)
		medidor.Somar(-1)
		conferirTexto(t, coletar(t, registro), "# HELP fiapx_em_andamento Em andamento.\n# TYPE fiapx_em_andamento gauge\nfiapx_em_andamento 1\n")
	})
}

func TestHistograma(t *testing.T) {
	t.Run("deve acumular as faixas, contar o que passa do ultimo limite e somar as duracoes", func(t *testing.T) {
		registro := NovoRegistro()
		histograma := registro.NovoHistograma("fiapx_duracao_segundos", "Duracao.", []float64{0.5, 1})
		for _, duracao := range []time.Duration{250 * time.Millisecond, 500 * time.Millisecond, time.Second, 3 * time.Second} {
			histograma.Observar(duracao, Rotulos{"resultado": "concluido"})
		}
		conferirTexto(t, coletar(t, registro), `# HELP fiapx_duracao_segundos Duracao.
# TYPE fiapx_duracao_segundos histogram
fiapx_duracao_segundos_bucket{resultado="concluido",le="0.5"} 2
fiapx_duracao_segundos_bucket{resultado="concluido",le="1"} 3
fiapx_duracao_segundos_bucket{resultado="concluido",le="+Inf"} 4
fiapx_duracao_segundos_sum{resultado="concluido"} 4.75
fiapx_duracao_segundos_count{resultado="concluido"} 4
`)
	})

	t.Run("deve mostrar zero antes da primeira observacao, tambem sem rotulos", func(t *testing.T) {
		registro := NovoRegistro()
		registro.NovoHistograma("fiapx_duracao_segundos", "Duracao.", []float64{1}).Iniciar(nil)
		if texto := coletar(t, registro); !strings.HasSuffix(texto, `fiapx_duracao_segundos_bucket{le="1"} 0
fiapx_duracao_segundos_bucket{le="+Inf"} 0
fiapx_duracao_segundos_sum 0
fiapx_duracao_segundos_count 0
`) {
			t.Fatalf("texto inesperado:\n%s", texto)
		}
	})
}

func TestRegistrarConsulta(t *testing.T) {
	t.Run("deve ler o valor a cada coleta", func(t *testing.T) {
		registro := NovoRegistro()
		quantidade := 0.0
		registro.RegistrarConsulta("fiapx_videos", "Videos.", func(contexto context.Context) ([]Amostra, error) {
			quantidade++
			return []Amostra{{Rotulos: Rotulos{"status": "ERRO"}, Valor: quantidade}}, nil
		})
		coletar(t, registro)
		if texto := coletar(t, registro); !strings.Contains(texto, `fiapx_videos{status="ERRO"} 2`) {
			t.Fatalf("esperava o valor da segunda coleta:\n%s", texto)
		}
	})

	t.Run("deve entregar as outras metricas quando uma consulta falha", func(t *testing.T) {
		registro := NovoRegistro()
		registro.RegistrarConsulta("fiapx_videos", "Videos.", func(contexto context.Context) ([]Amostra, error) {
			if _, temPrazo := contexto.Deadline(); !temPrazo {
				t.Error("a consulta precisa de um prazo")
			}
			return nil, errors.New("banco fora do ar")
		})
		registro.NovoContador("fiapx_teste_total", "Teste.").Incrementar(nil)
		conferirTexto(t, coletar(t, registro), "# HELP fiapx_teste_total Teste.\n# TYPE fiapx_teste_total counter\nfiapx_teste_total 1\n")
	})
}
