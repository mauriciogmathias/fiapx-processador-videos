package mensageriaeventos

import (
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
)

// Resultados de um processamento, como aparecem nas metricas.
const (
	resultadoConcluido       = "concluido"
	resultadoRecusado        = "recusado"
	resultadoSemOriginal     = "sem_original"
	resultadoFalhaTemporaria = "falha_temporaria"
)

// limitesDuracaoProcessamento vao de um video curto ate o tempo maximo do tratamento.
var limitesDuracaoProcessamento = []float64{1, 2.5, 5, 10, 20, 40, 60, 120, 180, 300, 540}

// MetricasProcessamento mostra se o processador esta rapido e se esta falhando (RL12).
type MetricasProcessamento struct {
	duracoes    *metricas.Histograma
	emAndamento *metricas.Medidor
}

func NovasMetricasProcessamento(registroMetricas *metricas.Registro) *MetricasProcessamento {
	metricasProcessamento := &MetricasProcessamento{
		duracoes: registroMetricas.NovoHistograma("fiapx_processamento_duracao_segundos",
			"Duracao de cada tentativa de processar um video, por resultado.", limitesDuracaoProcessamento),
		emAndamento: registroMetricas.NovoMedidor("fiapx_processamentos_em_andamento", "Videos em processamento agora."),
	}
	for _, resultado := range []string{resultadoConcluido, resultadoRecusado, resultadoSemOriginal, resultadoFalhaTemporaria} {
		metricasProcessamento.duracoes.Iniciar(metricas.Rotulos{"resultado": resultado})
	}
	return metricasProcessamento
}

func (metricasProcessamento *MetricasProcessamento) registrarInicio() {
	metricasProcessamento.emAndamento.Somar(1)
}

func (metricasProcessamento *MetricasProcessamento) registrarFim(resultado string, duracao time.Duration) {
	metricasProcessamento.emAndamento.Somar(-1)
	metricasProcessamento.duracoes.Observar(duracao, metricas.Rotulos{"resultado": resultado})
}
