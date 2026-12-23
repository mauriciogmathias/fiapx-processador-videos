package mensageriaeventos

import (
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
)

// Resultados de um pedido de e-mail, como aparecem nas metricas.
const (
	resultadoEnviada         = "enviada"
	resultadoRepetida        = "repetida"
	resultadoInvalida        = "invalida"
	resultadoFalhaTemporaria = "falha_temporaria"
)

// MetricasNotificacao mostra se os e-mails estao saindo (RF08, RL12).
type MetricasNotificacao struct {
	pedidos *metricas.Contador
}

func NovasMetricasNotificacao(registroMetricas *metricas.Registro) *MetricasNotificacao {
	metricasNotificacao := &MetricasNotificacao{pedidos: registroMetricas.NovoContador("fiapx_notificacoes_total",
		"Pedidos de e-mail tratados, por tipo e resultado.")}
	for _, tipo := range []string{eventos.TipoNotificacaoSolicitada, eventos.TipoSenhaNovaSolicitada} {
		for _, resultado := range []string{resultadoEnviada, resultadoRepetida, resultadoInvalida, resultadoFalhaTemporaria} {
			metricasNotificacao.pedidos.Iniciar(montarRotulos(tipo, resultado))
		}
	}
	return metricasNotificacao
}

func (metricasNotificacao *MetricasNotificacao) registrar(tipo string, resultado string) {
	metricasNotificacao.pedidos.Incrementar(montarRotulos(tipo, resultado))
}

func montarRotulos(tipo string, resultado string) metricas.Rotulos {
	return metricas.Rotulos{"tipo": tipo, "resultado": resultado}
}
