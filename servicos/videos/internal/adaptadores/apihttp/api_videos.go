// Package apihttp expoe o envio e a listagem de videos conforme docs/contratos/openapi/videos.yaml,
// alem da rota interna GET /saude. Toda rota exige o token, menos as publicas listadas aqui.
package apihttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/respostahttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/servidorhttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/tokenacesso"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/dominio"
)

type receptorVideos interface {
	Executar(contexto context.Context, pedido casosdeuso.PedidoEnvio) (dominio.Video, error)
}

type listadorVideos interface {
	Executar(contexto context.Context, identificadorUsuario uuid.UUID) ([]dominio.Video, error)
}

type validadorToken interface {
	Validar(token string) (tokenacesso.Identidade, error)
}

type Configuracao struct {
	// TamanhoMaximoVideoBytes e o limite do arquivo; o corpo do envio pode passar dele so pela
	// margem do formato multipart.
	TamanhoMaximoVideoBytes int64
	MaximoEnviosSimultaneos int
	PrazoRetencao           time.Duration
}

type ApiVideos struct {
	receberVideo     receptorVideos
	listarVideos     listadorVideos
	validador        validadorToken
	verificadorBanco servidorhttp.VerificadorDependencia
	escritor         *respostahttp.Escritor
	configuracao     Configuracao
	vagasEnvio       chan struct{}
}

func NovaApiVideos(receberVideo receptorVideos, listarVideos listadorVideos, validador validadorToken, verificadorBanco servidorhttp.VerificadorDependencia, escritor *respostahttp.Escritor, configuracao Configuracao) *ApiVideos {
	return &ApiVideos{
		receberVideo:     receberVideo,
		listarVideos:     listarVideos,
		validador:        validador,
		verificadorBanco: verificadorBanco,
		escritor:         escritor,
		configuracao:     configuracao,
		vagasEnvio:       make(chan struct{}, configuracao.MaximoEnviosSimultaneos),
	}
}

func (api *ApiVideos) Rotas(registrador *slog.Logger) http.Handler {
	roteadorPublico := http.NewServeMux()
	roteadorPublico.Handle("GET /saude", servidorhttp.NovoManipuladorSaude(api.verificadorBanco, api.escritor))

	roteadorProtegido := http.NewServeMux()
	roteadorProtegido.HandleFunc("POST /api/videos", api.enviar)
	roteadorProtegido.HandleFunc("GET /api/videos", api.listar)
	roteadorProtegido.HandleFunc("/", api.escritor.ResponderRotaInexistente)

	return servidorhttp.RegistrarRequisicoes(registrador, api.separarRotasPublicas(roteadorPublico, api.exigirToken(roteadorProtegido)))
}

// separarRotasPublicas manda ao roteador publico so as rotas que ele conhece; qualquer outra,
// inclusive uma rota nova esquecida, passa pela exigencia do token.
func (api *ApiVideos) separarRotasPublicas(roteadorPublico *http.ServeMux, protegido http.Handler) http.Handler {
	return http.HandlerFunc(func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		if _, padrao := roteadorPublico.Handler(requisicao); padrao != "" {
			roteadorPublico.ServeHTTP(escritorResposta, requisicao)
			return
		}
		protegido.ServeHTTP(escritorResposta, requisicao)
	})
}
