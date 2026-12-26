package mensageriaeventos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/dominio"
)

var (
	contexto       = context.Background()
	videoTeste     = uuid.MustParse("0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f")
	momentoTeste   = time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)
	erroTemporario = errors.New("armazenamento fora do ar")
)

const (
	chaveOriginalTeste        = "videos/0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f.mp4"
	duracaoProcessamentoTeste = 2 * time.Second
)

func obterMomentoTeste() time.Time { return momentoTeste }

type processadorTeste struct {
	erro          error
	pedidos       []casosdeuso.PedidoProcessamento
	tempoRestante time.Duration
	aoExecutar    func()
}

func (processador *processadorTeste) Executar(contexto context.Context, pedido casosdeuso.PedidoProcessamento) error {
	processador.pedidos = append(processador.pedidos, pedido)
	if prazo, definido := contexto.Deadline(); definido {
		processador.tempoRestante = time.Until(prazo)
	}
	if processador.aoExecutar != nil {
		processador.aoExecutar()
	}
	return processador.erro
}

func codificarEvento(t *testing.T, tipo string, conteudoEvento any) []byte {
	t.Helper()
	corpo, erro := eventos.Codificar(uuid.NewV7(), tipo, momentoTeste, conteudoEvento)
	if erro != nil {
		t.Fatal(erro)
	}
	return corpo
}

func tratar(processador *processadorTeste, corpo []byte) (mensageria.Resposta, string) {
	return tratarComMetricas(processador, corpo, metricas.NovoRegistro())
}

func tratarComMetricas(processador *processadorTeste, corpo []byte, registroMetricas *metricas.Registro) (mensageria.Resposta, string) {
	var log bytes.Buffer
	momentoAtual := momentoTeste
	avancarRelogio := func() time.Time {
		momentoAtual = momentoAtual.Add(duracaoProcessamentoTeste)
		return momentoAtual
	}
	tratador := NovoTratadorVideosEnviados(processador, NovasMetricasProcessamento(registroMetricas), slog.New(slog.NewTextHandler(&log, nil)), avancarRelogio)
	return tratador.Tratar(contexto, mensageria.Entrega{Corpo: corpo, NumeroTentativa: 2}), log.String()
}

func TestTratarVideoEnviado(t *testing.T) {
	corpoValido := codificarEvento(t, eventos.TipoVideoEnviado, eventos.VideoEnviado{IdentificadorVideo: videoTeste, ChaveObjetoVideo: chaveOriginalTeste})

	casos := []struct {
		nome      string
		erro      error
		resposta  mensageria.Resposta
		resultado string
	}{
		{"deve aceitar a mensagem quando o resultado foi publicado", nil, mensageria.Aceitar, "concluido"},
		{"deve aceitar a falha permanente ja publicada, para a mensagem morta nao trocar o motivo (RF08)", fmt.Errorf("%w: %w", casosdeuso.ErroFalhaPermanente, dominio.ErroVideoIlegivel), mensageria.Aceitar, "recusado"},
		{"deve descartar quando o original nao existe, para a mensagem morta levar o video a ERRO", casosdeuso.ErroVideoOriginalAusente, mensageria.Descartar, "sem_original"},
		{"deve repetir marcando falha qualquer outro erro (RL09)", erroTemporario, mensageria.RepetirComFalha, "falha_temporaria"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			processador := &processadorTeste{erro: caso.erro}
			registroMetricas := metricas.NovoRegistro()
			processador.aoExecutar = func() {
				conferirLinhasMetricas(t, registroMetricas, "fiapx_processamentos_em_andamento 1")
			}
			resposta, log := tratarComMetricas(processador, corpoValido, registroMetricas)
			esperado := casosdeuso.PedidoProcessamento{IdentificadorVideo: videoTeste, ChaveObjetoVideo: chaveOriginalTeste, Tentativa: 2}
			if resposta != caso.resposta || len(processador.pedidos) != 1 || processador.pedidos[0] != esperado {
				t.Fatalf("resposta=%v pedidos=%+v", resposta, processador.pedidos)
			}
			if !strings.Contains(log, videoTeste.String()) {
				t.Fatalf("o log devia identificar o video: %q", log)
			}
			conferirMetricas(t, registroMetricas, caso.resultado)
		})
	}
}

// conferirMetricas espera 1 tentativa de 2 segundos no resultado do caso, 0 nos outros e nenhum
// video em andamento.
func conferirMetricas(t *testing.T, registroMetricas *metricas.Registro, resultadoEsperado string) {
	t.Helper()
	linhasEsperadas := []string{
		"fiapx_processamentos_em_andamento 0",
		fmt.Sprintf("fiapx_processamento_duracao_segundos_sum{resultado=%q} 2", resultadoEsperado),
	}
	for _, resultado := range []string{"concluido", "recusado", "sem_original", "falha_temporaria"} {
		quantidade := 0
		if resultado == resultadoEsperado {
			quantidade = 1
		}
		linhasEsperadas = append(linhasEsperadas, fmt.Sprintf("fiapx_processamento_duracao_segundos_count{resultado=%q} %d", resultado, quantidade))
	}
	conferirLinhasMetricas(t, registroMetricas, linhasEsperadas...)
}

func conferirLinhasMetricas(t *testing.T, registroMetricas *metricas.Registro, linhasEsperadas ...string) {
	t.Helper()
	gravador := httptest.NewRecorder()
	registroMetricas.NovoManipulador(slog.New(slog.DiscardHandler))(gravador, httptest.NewRequest(http.MethodGet, "/metricas", nil))
	for _, linha := range linhasEsperadas {
		if !strings.Contains(gravador.Body.String(), linha+"\n") {
			t.Fatalf("falta %q em:\n%s", linha, gravador.Body.String())
		}
	}
}

func TestTratarComTempoMaximo(t *testing.T) {
	t.Run("deve limitar o tratamento a menos que o tempo de consumo da fila, de 10 min (ADR 0018)", func(t *testing.T) {
		processador := &processadorTeste{}
		tratar(processador, codificarEvento(t, eventos.TipoVideoEnviado, eventos.VideoEnviado{IdentificadorVideo: videoTeste, ChaveObjetoVideo: chaveOriginalTeste}))
		if processador.tempoRestante <= 0 || processador.tempoRestante >= 10*time.Minute {
			t.Fatalf("tempo restante inesperado: %s", processador.tempoRestante)
		}
	})
}

func TestTratarMensagemInvalida(t *testing.T) {
	casos := map[string][]byte{
		"deve descartar um JSON invalido":                 []byte("{"),
		"deve descartar um tipo de evento de outra fila":  codificarEvento(t, eventos.TipoVideoProcessado, eventos.VideoEnviado{IdentificadorVideo: videoTeste, ChaveObjetoVideo: chaveOriginalTeste}),
		"deve descartar um evento sem o video":            codificarEvento(t, eventos.TipoVideoEnviado, eventos.VideoEnviado{ChaveObjetoVideo: chaveOriginalTeste}),
		"deve descartar um evento sem a chave do video":   codificarEvento(t, eventos.TipoVideoEnviado, eventos.VideoEnviado{IdentificadorVideo: videoTeste}),
		"deve descartar um evento com o conteudo trocado": codificarEvento(t, eventos.TipoVideoEnviado, []string{"lista"}),
	}
	for nome, corpo := range casos {
		t.Run(nome, func(t *testing.T) {
			processador := &processadorTeste{}
			if resposta, _ := tratar(processador, corpo); resposta != mensageria.Descartar || len(processador.pedidos) != 0 {
				t.Fatalf("resposta=%v pedidos=%+v", resposta, processador.pedidos)
			}
		})
	}
}
