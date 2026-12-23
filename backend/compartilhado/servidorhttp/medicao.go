package servidorhttp

import (
	"net/http"
	"strconv"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
)

// rotaNaoIdentificada junta os pedidos recusados antes de chegar a uma rota, como os sem token.
const rotaNaoIdentificada = "nao identificada"

// limitesDuracaoRequisicao vao de uma consulta ao cache ate o envio de um video grande.
var limitesDuracaoRequisicao = []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 60, 300}

// classesResposta sao poucas, por isso o contador delas comeca em zero e mostra ate a primeira falha.
// O histograma, por rota e status, so ganha cada serie na primeira ocorrencia.
var classesResposta = []string{"2xx", "3xx", "4xx", "5xx"}

// MedirRequisicoes conta as respostas por classe e mede a duracao de cada requisicao por rota e
// status. A rota e o padrao do roteador, nunca o caminho, que tem o identificador do video.
func MedirRequisicoes(registroMetricas *metricas.Registro, proximo http.Handler) http.Handler {
	duracoes := registroMetricas.NovoHistograma("fiapx_http_requisicao_duracao_segundos",
		"Duracao das requisicoes HTTP, por rota e status.", limitesDuracaoRequisicao)
	respostas := registroMetricas.NovoContador("fiapx_http_respostas_total", "Respostas HTTP, por classe do status.")
	for _, classe := range classesResposta {
		respostas.Iniciar(metricas.Rotulos{"classe": classe})
	}
	return http.HandlerFunc(func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		inicio := time.Now()
		escritorComStatus := &escritorQueGuardaStatus{ResponseWriter: escritorResposta, codigoStatus: http.StatusOK}
		proximo.ServeHTTP(escritorComStatus, requisicao)
		if caminhosSondas[requisicao.URL.Path] {
			return
		}
		rota := requisicao.Pattern
		if rota == "" {
			rota = rotaNaoIdentificada
		}
		respostas.Incrementar(metricas.Rotulos{"classe": montarClasseResposta(escritorComStatus.codigoStatus)})
		duracoes.Observar(time.Since(inicio), metricas.Rotulos{"rota": rota, "status": strconv.Itoa(escritorComStatus.codigoStatus)})
	})
}

func montarClasseResposta(codigoStatus int) string {
	const codigosPorClasse = 100
	return strconv.Itoa(codigoStatus/codigosPorClasse) + "xx"
}
