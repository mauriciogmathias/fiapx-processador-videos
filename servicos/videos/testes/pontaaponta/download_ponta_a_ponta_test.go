package pontaaponta

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"mime"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/mensageria"
)

var conteudoZipTeste = []byte("PK\x03\x04 zip com os frames do teste")

type linkDownload struct {
	Url      string    `json:"url"`
	ExpiraEm time.Time `json:"expiraEm"`
}

// concluirComZip grava o zip e publica o resultado, como o processador faria, e espera o CONCLUIDO.
func (ambiente ambientePontaAPonta) concluirComZip(t *testing.T, token string, video videoResposta) {
	t.Helper()
	chaveZip := "zips/" + video.Identificador.String() + ".zip"
	if _, erro := ambiente.armazenamento.GravarObjeto(context.Background(), chaveZip, bytes.NewReader(conteudoZipTeste)); erro != nil {
		t.Fatalf("gravar o zip: %v", erro)
	}
	ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoVideoProcessado, eventos.VideoProcessado{
		IdentificadorVideo: video.Identificador, ChaveObjetoZip: chaveZip, QuantidadeFrames: quantidadeFramesTeste,
		TamanhoZipBytes: int64(len(conteudoZipTeste)), Tentativa: 1,
	})
	ambiente.aguardarVideo(t, token, video.Identificador, func(listado videoResposta) bool { return listado.Status == "CONCLUIDO" })
}

func (ambiente ambientePontaAPonta) pedirLink(t *testing.T, token string, identificadorVideo uuid.UUID) respostaHttp {
	t.Helper()
	requisicao, erro := http.NewRequest(http.MethodPost, ambiente.urlVideos+"/api/videos/"+identificadorVideo.String()+"/link-download", nil)
	if erro != nil {
		t.Fatalf("montar requisicao: %v", erro)
	}
	requisicao.Header.Set("Authorization", "Bearer "+token)
	return ambiente.enviarRequisicao(t, requisicao)
}

// baixar abre a URL do link sem o token de acesso, como o navegador faria.
func (ambiente ambientePontaAPonta) baixar(t *testing.T, caminho string) respostaHttp {
	t.Helper()
	requisicao, erro := http.NewRequest(http.MethodGet, ambiente.urlVideos+caminho, nil)
	if erro != nil {
		t.Fatalf("montar requisicao: %v", erro)
	}
	return ambiente.enviarRequisicao(t, requisicao)
}

func lerLink(t *testing.T, resposta respostaHttp) linkDownload {
	t.Helper()
	var link linkDownload
	if resposta.codigoStatus != http.StatusOK || json.Unmarshal(resposta.corpo, &link) != nil {
		t.Fatalf("esperava 200 com o link, recebeu %d %s", resposta.codigoStatus, resposta.corpo)
	}
	return link
}

func conferirCodigoErro(t *testing.T, resposta respostaHttp, codigoStatus int, codigo string) {
	t.Helper()
	var corpoErro struct {
		Codigo string `json:"codigo"`
	}
	if resposta.codigoStatus != codigoStatus || json.Unmarshal(resposta.corpo, &corpoErro) != nil || corpoErro.Codigo != codigo {
		t.Fatalf("esperava %d %s, recebeu %d %s", codigoStatus, codigo, resposta.codigoStatus, resposta.corpo)
	}
}

func TestDownloadPontaAPonta(t *testing.T) {
	ambiente := prepararAmbiente(t)
	token := ambiente.entrarComUsuarioNovo(t)
	concluido := ambiente.enviarVideoAceito(t, token, "aula técnica.mp4")
	ambiente.concluirComZip(t, token, concluido)

	t.Run("deve apagar o video original depois de confirmar a conclusao", func(t *testing.T) {
		chaveVideo := "videos/" + concluido.Identificador.String() + ".mp4"
		aguardar(t, func() bool {
			objeto, _, erro := ambiente.armazenamento.AbrirObjeto(context.Background(), chaveVideo)
			if erro == nil {
				if erroFechamento := objeto.Close(); erroFechamento != nil {
					t.Fatalf("fechar objeto: %v", erroFechamento)
				}
				return false
			}
			if !errors.Is(erro, armazenamento.ErroObjetoInexistente) {
				t.Fatalf("consultar o original: %v", erro)
			}
			return true
		}, func() string { return "o video original nao foi apagado" })
	})

	t.Run("deve gerar o link e baixar o zip com o nome do video, sem o token de acesso", func(t *testing.T) {
		link := lerLink(t, ambiente.pedirLink(t, token, concluido.Identificador))
		if !strings.HasPrefix(link.Url, "/api/videos/"+concluido.Identificador.String()+"/arquivo?token=") || time.Until(link.ExpiraEm) > 5*time.Minute {
			t.Fatalf("link inesperado: %+v", link)
		}
		resposta := ambiente.baixar(t, link.Url)
		if resposta.codigoStatus != http.StatusOK || !bytes.Equal(resposta.corpo, conteudoZipTeste) || resposta.cabecalhos.Get("Content-Type") != "application/zip" {
			t.Fatalf("download inesperado: %d %v", resposta.codigoStatus, resposta.cabecalhos)
		}
		_, parametros, erro := mime.ParseMediaType(resposta.cabecalhos.Get("Content-Disposition"))
		if erro != nil || parametros["filename"] != "aula técnica.zip" {
			t.Fatalf("nome do arquivo inesperado: %q (%v)", resposta.cabecalhos.Get("Content-Disposition"), erro)
		}
	})

	t.Run("deve recusar com 403 o link adulterado", func(t *testing.T) {
		link := lerLink(t, ambiente.pedirLink(t, token, concluido.Identificador))
		conferirCodigoErro(t, ambiente.baixar(t, link.Url+"x"), http.StatusForbidden, "LINK_INVALIDO")
	})

	t.Run("deve recusar com 403 o link de um video usado em outro", func(t *testing.T) {
		link := lerLink(t, ambiente.pedirLink(t, token, concluido.Identificador))
		outroVideo := strings.Replace(link.Url, concluido.Identificador.String(), uuid.NewV7().String(), 1)
		conferirCodigoErro(t, ambiente.baixar(t, outroVideo), http.StatusForbidden, "LINK_INVALIDO")
	})

	t.Run("deve responder 409 ao pedir o link de um video que nao terminou", func(t *testing.T) {
		recebido := ambiente.enviarVideoAceito(t, token, "aula pendente.mp4")
		conferirCodigoErro(t, ambiente.pedirLink(t, token, recebido.Identificador), http.StatusConflict, "VIDEO_NAO_CONCLUIDO")
	})

	t.Run("deve responder 404 ao pedir o link do video de outro usuario", func(t *testing.T) {
		conferirCodigoErro(t, ambiente.pedirLink(t, ambiente.entrarComUsuarioNovo(t), concluido.Identificador), http.StatusNotFound, "VIDEO_NAO_ENCONTRADO")
	})
}
