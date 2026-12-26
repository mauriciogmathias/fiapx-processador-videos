package servidorhttp

import (
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/respostahttp"
)

const tempoMaximoRequisicaoInterna = 10 * time.Second

// NovoServidorInterno atende so GET /saude e GET /metricas, para os servicos que consomem filas e
// nao tem API.
func NovoServidorInterno(portaHttp string, verificador VerificadorDependencia, registroMetricas *metricas.Registro, registrador *slog.Logger) *http.Server {
	roteador := http.NewServeMux()
	roteador.Handle("GET /saude", NovoManipuladorSaude(verificador, respostahttp.NovoEscritor(registrador)))
	roteador.Handle("GET /metricas", registroMetricas.NovoManipulador(registrador))
	return NovoServidor(Configuracao{
		Endereco:           net.JoinHostPort("", portaHttp),
		TempoMaximoLeitura: tempoMaximoRequisicaoInterna,
		TempoMaximoEscrita: tempoMaximoRequisicaoInterna,
	}, RegistrarRequisicoes(registrador, roteador), registrador)
}
