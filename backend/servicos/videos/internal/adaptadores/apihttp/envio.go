package apihttp

import (
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const (
	campoArquivo = "arquivo"
	// Opcional e igual em toda repeticao do mesmo envio
	cabecalhoCodigoEnvio = "Codigo-Envio"
	// Cabe as fronteiras e os cabecalhos das partes do multipart, que nao contam no tamanho do video.
	margemCorpoMultipartBytes = 1 << 20
	segundosAteNovoEnvio      = 5
	bytesPorMegabyte          = 1 << 20
)

const (
	codigoArquivoAusente        = "ARQUIVO_AUSENTE"
	mensagemArquivoAusente      = "Selecione um vídeo para enviar."
	codigoArquivoMuitoGrande    = "ARQUIVO_MUITO_GRANDE"
	codigoFormatoNaoAceito      = "FORMATO_NAO_ACEITO"
	mensagemConteudoInesperado  = "O arquivo está vazio, danificado ou não é um vídeo do formato indicado no nome."
	codigoCodigoEnvioInvalido   = "CODIGO_ENVIO_INVALIDO"
	mensagemCodigoEnvioInvalido = "O código do envio é inválido."
	codigoServicoSaturado       = "SERVICO_SATURADO"
	mensagemServicoSaturado     = "Muitos envios ao mesmo tempo. O envio será repetido em instantes."
)

var erroArquivoAusente = errors.New("a requisicao nao tem o campo arquivo")

// enviar le o corpo em streaming, parte a parte, sem gravar em disco nem carregar o video na
// memoria; o 202 so sai depois de o video estar gravado e registrado (RF05).
func (api *ApiVideos) enviar(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	if !api.ocuparVagaEnvio() {
		escritorResposta.Header().Set("Retry-After", strconv.Itoa(segundosAteNovoEnvio))
		api.escritor.EscreverErro(escritorResposta, http.StatusServiceUnavailable, codigoServicoSaturado, mensagemServicoSaturado)
		return
	}
	defer api.liberarVagaEnvio()

	codigoEnvio, erro := lerCodigoEnvio(requisicao)
	if erro != nil {
		api.escritor.EscreverErro(escritorResposta, http.StatusBadRequest, codigoCodigoEnvioInvalido, mensagemCodigoEnvioInvalido)
		return
	}
	requisicao.Body = http.MaxBytesReader(escritorResposta, requisicao.Body, api.configuracao.TamanhoMaximoVideoBytes+margemCorpoMultipartBytes)
	parteArquivo, erro := encontrarParteArquivo(requisicao)
	if erro != nil {
		api.escreverErroEnvio(escritorResposta, requisicao, erro)
		return
	}
	video, erro := api.casosDeUso.ReceberVideo.Executar(requisicao.Context(), casosdeuso.PedidoEnvio{
		Dono:        lerDono(requisicao),
		CodigoEnvio: codigoEnvio,
		NomeArquivo: lerNomeArquivo(parteArquivo),
		Conteudo:    parteArquivo,
	})
	if erro != nil {
		api.escreverErroEnvio(escritorResposta, requisicao, erro)
		return
	}
	rastreamento.AnotarTrechoAtual(requisicao.Context(), rastreamento.Atributos{rastreamento.AtributoVideo: video.Identificador.String()})
	api.escritor.EscreverJson(escritorResposta, http.StatusAccepted, api.montarVideoResposta(video))
}

func lerCodigoEnvio(requisicao *http.Request) (uuid.UUID, error) {
	codigo := requisicao.Header.Get(cabecalhoCodigoEnvio)
	if codigo == "" {
		return uuid.UUID{}, nil
	}
	return uuid.Parse(codigo)
}

// lerNomeArquivo desfaz a troca das aspas por %22 que todo navegador faz no formulario. O resto do nome
// vem como e: um arquivo chamado "50%2e.mp4" nao pode mudar.
func lerNomeArquivo(parteArquivo *multipart.Part) string {
	return strings.ReplaceAll(parteArquivo.FileName(), "%22", `"`)
}

func (api *ApiVideos) ocuparVagaEnvio() bool {
	select {
	case api.vagasEnvio <- struct{}{}:
		return true
	default:
		return false
	}
}

func (api *ApiVideos) liberarVagaEnvio() {
	<-api.vagasEnvio
}

// encontrarParteArquivo pula as outras partes ate a do campo arquivo; uma parte sem nome de
// arquivo e um formulario enviado sem o video escolhido.
func encontrarParteArquivo(requisicao *http.Request) (*multipart.Part, error) {
	leitorPartes, erro := requisicao.MultipartReader()
	if erro != nil {
		return nil, fmt.Errorf("%w: %w", erroArquivoAusente, erro)
	}
	for {
		parte, erro := leitorPartes.NextPart()
		if erro != nil {
			return nil, fmt.Errorf("%w: %w", erroArquivoAusente, erro)
		}
		if parte.FormName() == campoArquivo && parte.FileName() != "" {
			return parte, nil
		}
	}
}

func (api *ApiVideos) escreverErroEnvio(escritorResposta http.ResponseWriter, requisicao *http.Request, erro error) {
	var erroCorpoGrande *http.MaxBytesError
	switch {
	case errors.Is(erro, dominio.ErroArquivoMuitoGrande), errors.As(erro, &erroCorpoGrande):
		api.escritor.EscreverErro(escritorResposta, http.StatusRequestEntityTooLarge, codigoArquivoMuitoGrande,
			fmt.Sprintf("O vídeo excede o limite de %d MB.", api.configuracao.TamanhoMaximoVideoBytes/bytesPorMegabyte))
	case errors.Is(erro, dominio.ErroFormatoNaoAceito):
		api.escritor.EscreverErro(escritorResposta, http.StatusUnsupportedMediaType, codigoFormatoNaoAceito, mensagemFormatoNaoAceito)
	case errors.Is(erro, dominio.ErroConteudoInesperado):
		api.escritor.EscreverErro(escritorResposta, http.StatusUnsupportedMediaType, codigoFormatoNaoAceito, mensagemConteudoInesperado)
	case errors.Is(erro, erroArquivoAusente):
		api.escritor.EscreverErro(escritorResposta, http.StatusBadRequest, codigoArquivoAusente, mensagemArquivoAusente)
	default:
		api.escritor.EscreverErroInterno(escritorResposta, requisicao, erro)
	}
}
