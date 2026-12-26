package apihttp

import (
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const (
	parametroIdentificadorVideo = "idVideo"
	parametroTokenDownload      = "token"
	tipoConteudoZip             = "application/zip"
)

const (
	codigoVideoNaoEncontrado   = "VIDEO_NAO_ENCONTRADO"
	mensagemVideoNaoEncontrado = "Vídeo não encontrado."
	codigoVideoNaoConcluido    = "VIDEO_NAO_CONCLUIDO"
	mensagemVideoNaoConcluido  = "O vídeo ainda não terminou de ser processado."
	codigoArquivoExpirado      = "ARQUIVO_EXPIRADO"
	mensagemArquivoExpirado    = "O prazo para baixar este arquivo terminou, e ele foi apagado."
	codigoLinkInvalido         = "LINK_INVALIDO"
	mensagemLinkInvalido       = "O link de download é inválido ou expirou. Gere um novo link na lista de vídeos."
)

// linkDownloadResposta e o schema LinkDownload do contrato.
type linkDownloadResposta struct {
	Url      string    `json:"url"`
	ExpiraEm time.Time `json:"expiraEm"`
}

func (api *ApiVideos) gerarLinkDownload(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	identificadorVideo, valido := lerIdentificadorVideo(requisicao)
	if !valido {
		api.escritor.EscreverErro(escritorResposta, http.StatusNotFound, codigoVideoNaoEncontrado, mensagemVideoNaoEncontrado)
		return
	}
	link, erro := api.casosDeUso.GerarLinkDownload.Executar(requisicao.Context(), lerDono(requisicao).IdentificadorUsuario, identificadorVideo)
	if erro != nil {
		api.escreverErroDownload(escritorResposta, requisicao, erro)
		return
	}
	api.escritor.EscreverJson(escritorResposta, http.StatusOK, linkDownloadResposta{
		Url:      montarCaminhoArquivo(identificadorVideo, link.Token),
		ExpiraEm: link.ExpiraEm,
	})
}

// montarCaminhoArquivo devolve um caminho relativo: a pagina e a API ficam na mesma origem.
func montarCaminhoArquivo(identificadorVideo uuid.UUID, token string) string {
	return "/api/videos/" + identificadorVideo.String() + "/arquivo?" + url.Values{parametroTokenDownload: {token}}.Encode()
}

// baixarArquivo transmite o zip em streaming, sem carregar o arquivo na memoria (ADR 0009).
func (api *ApiVideos) baixarArquivo(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	identificadorVideo, valido := lerIdentificadorVideo(requisicao)
	if !valido {
		api.escreverErroDownload(escritorResposta, requisicao, casosdeuso.ErroLinkInvalido)
		return
	}
	arquivo, erro := api.casosDeUso.BaixarArquivo.Executar(requisicao.Context(), identificadorVideo, requisicao.URL.Query().Get(parametroTokenDownload))
	if erro != nil {
		api.escreverErroDownload(escritorResposta, requisicao, erro)
		return
	}
	cabecalhos := escritorResposta.Header()
	cabecalhos.Set("Content-Type", tipoConteudoZip)
	cabecalhos.Set("Content-Length", strconv.FormatInt(arquivo.Conteudo.TamanhoBytes, 10))
	// FormatMediaType aplica a codificacao da RFC 2231 aos nomes com acento ou aspas (ADR 0016).
	cabecalhos.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": arquivo.NomeArquivo}))
	api.escritor.TransmitirConteudo(escritorResposta, requisicao, arquivo.Conteudo.Conteudo)
}

func lerIdentificadorVideo(requisicao *http.Request) (uuid.UUID, bool) {
	identificador, erro := uuid.Parse(requisicao.PathValue(parametroIdentificadorVideo))
	return identificador, erro == nil
}

func (api *ApiVideos) escreverErroDownload(escritorResposta http.ResponseWriter, requisicao *http.Request, erro error) {
	switch {
	case errors.Is(erro, dominio.ErroVideoNaoEncontrado):
		api.escritor.EscreverErro(escritorResposta, http.StatusNotFound, codigoVideoNaoEncontrado, mensagemVideoNaoEncontrado)
	case errors.Is(erro, dominio.ErroVideoNaoConcluido):
		api.escritor.EscreverErro(escritorResposta, http.StatusConflict, codigoVideoNaoConcluido, mensagemVideoNaoConcluido)
	case errors.Is(erro, dominio.ErroArquivoExpirado):
		api.escritor.EscreverErro(escritorResposta, http.StatusGone, codigoArquivoExpirado, mensagemArquivoExpirado)
	case errors.Is(erro, casosdeuso.ErroLinkInvalido):
		api.escritor.EscreverErro(escritorResposta, http.StatusForbidden, codigoLinkInvalido, mensagemLinkInvalido)
	default:
		api.escritor.EscreverErroInterno(escritorResposta, requisicao, erro)
	}
}
