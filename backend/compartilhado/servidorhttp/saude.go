package servidorhttp

import (
	"context"
	"net/http"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/respostahttp"
)

// Curto o bastante para o healthcheck do orquestrador nao ficar esperando uma dependencia travada.
const tempoMaximoVerificacaoSaude = 2 * time.Second

// VerificadorDependencia confirma que a dependencia essencial do servico (o banco) responde.
type VerificadorDependencia interface {
	PingContext(contexto context.Context) error
}

type corpoSaude struct {
	Situacao string `json:"situacao"`
}

// NovoManipuladorSaude atende GET /saude, so na rede interna: 200 com a dependencia
// respondendo, 503 sem ela.
func NovoManipuladorSaude(verificador VerificadorDependencia, escritor *respostahttp.Escritor) http.HandlerFunc {
	return func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		contextoVerificacao, cancelar := context.WithTimeout(requisicao.Context(), tempoMaximoVerificacaoSaude)
		defer cancelar()
		if erro := verificador.PingContext(contextoVerificacao); erro != nil {
			escritor.EscreverJson(escritorResposta, http.StatusServiceUnavailable, corpoSaude{Situacao: "indisponivel"})
			return
		}
		escritor.EscreverJson(escritorResposta, http.StatusOK, corpoSaude{Situacao: "disponivel"})
	}
}
