package servidorhttp

import (
	"net/http"
	"strconv"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
)

// RastrearRequisicoes abre o rastro de cada pedido que muda algo. As consultas (GET) ficam de fora: a
// pagina repete a listagem a cada 5 s, e isso tiraria da memoria do coletor os rastros dos videos; a
// duracao delas ja esta nas metricas. Um rastro vindo do cliente e ignorado, porque esta e a entrada
// publica do sistema.
func RastrearRequisicoes(proximo http.Handler) http.Handler {
	return http.HandlerFunc(func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		if requisicao.Method == http.MethodGet {
			proximo.ServeHTTP(escritorResposta, requisicao)
			return
		}
		contexto, trecho := rastreamento.IniciarTrecho(requisicao.Context(), rastreamento.Requisicao, requisicao.Method, nil)
		requisicaoRastreada := requisicao.WithContext(contexto)
		escritorComStatus := &escritorQueGuardaStatus{ResponseWriter: escritorResposta, codigoStatus: http.StatusOK}
		proximo.ServeHTTP(escritorComStatus, requisicaoRastreada)
		trecho.Renomear(identificarRota(requisicaoRastreada))
		trecho.Encerrar(escritorComStatus.codigoStatus >= http.StatusInternalServerError,
			rastreamento.Atributos{"status": strconv.Itoa(escritorComStatus.codigoStatus)})
	})
}
