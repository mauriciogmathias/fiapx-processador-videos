// Package apihttp expoe o envio, a listagem e o download dos videos conforme
// docs/contratos/openapi/videos.yaml, alem da rota interna GET /saude. Toda rota exige o token,
// menos as publicas listadas aqui.
package apihttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/respostahttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/servidorhttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/tokenacesso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

type receptorVideos interface {
	Executar(contexto context.Context, pedido casosdeuso.PedidoEnvio) (dominio.Video, error)
}

type listadorVideos interface {
	Executar(contexto context.Context, identificadorUsuario uuid.UUID) ([]dominio.Video, error)
}

type geradorLinkDownload interface {
	Executar(contexto context.Context, identificadorUsuario uuid.UUID, identificadorVideo uuid.UUID) (casosdeuso.LinkDownload, error)
}

type baixadorArquivo interface {
	Executar(contexto context.Context, identificadorVideo uuid.UUID, token string) (casosdeuso.ArquivoDownload, error)
}

// CasosDeUso agrupa o que a API chama, um caso de uso por rota.
type CasosDeUso struct {
	ReceberVideo      receptorVideos
	ListarVideos      listadorVideos
	GerarLinkDownload geradorLinkDownload
	BaixarArquivo     baixadorArquivo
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
	casosDeUso       CasosDeUso
	validador        validadorToken
	verificadorBanco servidorhttp.VerificadorDependencia
	escritor         *respostahttp.Escritor
	configuracao     Configuracao
	vagasEnvio       chan struct{}
}

func NovaApiVideos(casosDeUso CasosDeUso, validador validadorToken, verificadorBanco servidorhttp.VerificadorDependencia, escritor *respostahttp.Escritor, configuracao Configuracao) *ApiVideos {
	return &ApiVideos{
		casosDeUso:       casosDeUso,
		validador:        validador,
		verificadorBanco: verificadorBanco,
		escritor:         escritor,
		configuracao:     configuracao,
		vagasEnvio:       make(chan struct{}, configuracao.MaximoEnviosSimultaneos),
	}
}

func (api *ApiVideos) Rotas(registroMetricas *metricas.Registro, registrador *slog.Logger) http.Handler {
	roteadorPublico := http.NewServeMux()
	roteadorPublico.Handle("GET /saude", servidorhttp.NovoManipuladorSaude(api.verificadorBanco, api.escritor))
	roteadorPublico.Handle("GET /metricas", registroMetricas.NovoManipulador(registrador))
	// A autorizacao do download vem do token de download na URL, nao do token de acesso (ADR 0009).
	roteadorPublico.HandleFunc("GET /api/videos/{idVideo}/arquivo", api.baixarArquivo)

	roteadorProtegido := http.NewServeMux()
	roteadorProtegido.HandleFunc("POST /api/videos", api.enviar)
	roteadorProtegido.HandleFunc("GET /api/videos", api.listar)
	roteadorProtegido.HandleFunc("POST /api/videos/{idVideo}/link-download", api.gerarLinkDownload)
	roteadorProtegido.HandleFunc("/", api.escritor.ResponderRotaInexistente)

	rotas := api.separarRotasPublicas(roteadorPublico, api.exigirToken(roteadorProtegido))
	return servidorhttp.RastrearRequisicoes(servidorhttp.RegistrarRequisicoes(registrador, servidorhttp.MedirRequisicoes(registroMetricas, rotas)))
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
