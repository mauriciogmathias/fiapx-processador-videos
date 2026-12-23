package pontaaponta

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"image/png"
	"mime"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/armazenamento"
)

type linkDownload struct {
	Url      string    `json:"url"`
	ExpiraEm time.Time `json:"expiraEm"`
}

// conferirFramesDoZip abre o zip baixado e decodifica cada PNG: 1 por segundo de video (RL07).
func conferirFramesDoZip(t *testing.T, conteudo []byte) {
	t.Helper()
	leitor, erro := zip.NewReader(bytes.NewReader(conteudo), int64(len(conteudo)))
	if erro != nil || len(leitor.File) != quantidadeFramesTeste {
		t.Fatalf("esperava um zip com %d frames, recebeu %d bytes (erro %v)", quantidadeFramesTeste, len(conteudo), erro)
	}
	for indice, arquivo := range leitor.File {
		frame, erro := arquivo.Open()
		if erro != nil {
			t.Fatalf("abrir %s: %v", arquivo.Name, erro)
		}
		_, erro = png.Decode(frame)
		if erro := errors.Join(erro, frame.Close()); erro != nil || arquivo.Name != fmt.Sprintf("frame_%04d.png", indice+1) {
			t.Fatalf("frame %d inesperado: %s (erro %v)", indice+1, arquivo.Name, erro)
		}
	}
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
	concluido := ambiente.enviarVideoAceito(t, token, "aula técnica.mp4", videoTresSegundos)
	ambiente.aguardarStatus(t, token, concluido.Identificador, "CONCLUIDO")

	t.Run("deve apagar o video original depois de confirmar a conclusao", func(t *testing.T) {
		chaveVideo := montarChaveOriginal(concluido.Identificador)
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

	t.Run("deve gerar o link e baixar o zip com os frames e o nome do video, sem o token de acesso (RF03)", func(t *testing.T) {
		link := lerLink(t, ambiente.pedirLink(t, token, concluido.Identificador))
		if !strings.HasPrefix(link.Url, "/api/videos/"+concluido.Identificador.String()+"/arquivo?token=") || time.Until(link.ExpiraEm) > 5*time.Minute {
			t.Fatalf("link inesperado: %+v", link)
		}
		resposta := ambiente.baixar(t, link.Url)
		if resposta.codigoStatus != http.StatusOK || resposta.cabecalhos.Get("Content-Type") != "application/zip" {
			t.Fatalf("download inesperado: %d %v", resposta.codigoStatus, resposta.cabecalhos)
		}
		conferirFramesDoZip(t, resposta.corpo)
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

	t.Run("deve responder 409 ao pedir o link de um video que nao foi concluido", func(t *testing.T) {
		// Vale para RECEBIDO, PROCESSANDO e ERRO, entao nao importa em que ponto ele esta.
		naoConcluido := ambiente.enviarVideoAceito(t, token, "aula ilegivel.mp4", videoIlegivel)
		conferirCodigoErro(t, ambiente.pedirLink(t, token, naoConcluido.Identificador), http.StatusConflict, "VIDEO_NAO_CONCLUIDO")
	})

	t.Run("deve responder 404 ao pedir o link do video de outro usuario", func(t *testing.T) {
		conferirCodigoErro(t, ambiente.pedirLink(t, ambiente.entrarComUsuarioNovo(t), concluido.Identificador), http.StatusNotFound, "VIDEO_NAO_ENCONTRADO")
	})
}
