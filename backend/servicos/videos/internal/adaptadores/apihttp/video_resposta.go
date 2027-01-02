package apihttp

import (
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

// mensagemFormatoNaoAceito lista as extensoes do dominio, para a mensagem nunca divergir da regra.
var mensagemFormatoNaoAceito = montarMensagemFormatoNaoAceito(dominio.ExtensoesAceitas)

func montarMensagemFormatoNaoAceito(extensoes []string) string {
	ultima := len(extensoes) - 1
	return "Envie um vídeo " + strings.Join(extensoes[:ultima], ", ") + " ou " + extensoes[ultima] + "."
}

// videoResposta e o schema Video do contrato; os campos opcionais sem valor saem como null.
type videoResposta struct {
	Identificador    uuid.UUID  `json:"id"`
	CodigoEnvio      *uuid.UUID `json:"codigoEnvio"`
	NomeArquivo      string     `json:"nomeArquivo"`
	TamanhoBytes     int64      `json:"tamanhoBytes"`
	Status           string     `json:"status"`
	QuantidadeFrames *int       `json:"quantidadeFrames"`
	MensagemErro     *string    `json:"mensagemErro"`
	RecebidoEm       time.Time  `json:"recebidoEm"`
	AtualizadoEm     time.Time  `json:"atualizadoEm"`
	DisponivelAte    *time.Time `json:"disponivelAte"`
	ArquivoExpirado  bool       `json:"arquivoExpirado"`
}

type listagemResposta struct {
	Videos []videoResposta `json:"videos"`
}

func (api *ApiVideos) montarVideoResposta(video dominio.Video) videoResposta {
	resposta := videoResposta{
		Identificador:   video.Identificador,
		NomeArquivo:     video.NomeArquivo,
		TamanhoBytes:    video.TamanhoBytes,
		Status:          string(video.Status),
		RecebidoEm:      video.RecebidoEm,
		AtualizadoEm:    video.AtualizadoEm,
		ArquivoExpirado: video.ArquivosExpirados(),
	}
	if video.CodigoEnvio != (uuid.UUID{}) {
		resposta.CodigoEnvio = &video.CodigoEnvio
	}
	if video.Status == dominio.StatusConcluido {
		resposta.QuantidadeFrames = &video.QuantidadeFrames
	}
	if video.Status == dominio.StatusErro {
		mensagem := video.MotivoErro.Mensagem()
		resposta.MensagemErro = &mensagem
	}
	if disponivelAte, definido := video.DisponivelAte(api.configuracao.PrazoRetencao); definido {
		resposta.DisponivelAte = &disponivelAte
	}
	return resposta
}

func (api *ApiVideos) listar(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	videos, erro := api.casosDeUso.ListarVideos.Executar(requisicao.Context(), lerDono(requisicao).IdentificadorUsuario)
	if erro != nil {
		api.escritor.EscreverErroInterno(escritorResposta, requisicao, erro)
		return
	}
	// Uma lista vazia sai como [], nunca como null.
	resposta := listagemResposta{Videos: make([]videoResposta, 0, len(videos))}
	for _, video := range videos {
		resposta.Videos = append(resposta.Videos, api.montarVideoResposta(video))
	}
	api.escritor.EscreverJson(escritorResposta, http.StatusOK, resposta)
}
