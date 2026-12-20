package apihttp

import (
	"context"
	"net/http"
	"time"
)

// Curto o bastante para o healthcheck do orquestrador nao ficar esperando um banco travado.
const tempoMaximoVerificacaoBanco = 2 * time.Second

type corpoSaude struct {
	Situacao string `json:"situacao"`
}

// informarSaude atende GET /saude, so na rede interna: 200 com o banco respondendo, 503 sem ele.
func (api *ApiAutenticacao) informarSaude(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	contextoVerificacao, cancelar := context.WithTimeout(requisicao.Context(), tempoMaximoVerificacaoBanco)
	defer cancelar()
	if erro := api.verificadorBanco.PingContext(contextoVerificacao); erro != nil {
		api.escritor.EscreverJson(escritorResposta, http.StatusServiceUnavailable, corpoSaude{Situacao: "indisponivel"})
		return
	}
	api.escritor.EscreverJson(escritorResposta, http.StatusOK, corpoSaude{Situacao: "disponivel"})
}
