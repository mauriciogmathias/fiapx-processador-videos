package apihttp

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const (
	tokenDownloadTeste = "1766325600.assinatura_com-caracteres"
	conteudoZipTeste   = "conteudo do zip"
)

var identificadorVideoTeste = uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f31")

type geradorLinkTeste struct {
	usuarioRecebido, videoRecebido uuid.UUID
	erroDevolvido                  error
}

func (gerador *geradorLinkTeste) Executar(contexto context.Context, identificadorUsuario uuid.UUID, identificadorVideo uuid.UUID) (casosdeuso.LinkDownload, error) {
	gerador.usuarioRecebido, gerador.videoRecebido = identificadorUsuario, identificadorVideo
	if gerador.erroDevolvido != nil {
		return casosdeuso.LinkDownload{}, gerador.erroDevolvido
	}
	return casosdeuso.LinkDownload{Token: tokenDownloadTeste, ExpiraEm: momentoTeste.Add(5 * time.Minute)}, nil
}

// conteudoRastreado avisa quando a API fecha o conteudo do armazenamento.
type conteudoRastreado struct {
	io.Reader
	fechado bool
}

func (conteudo *conteudoRastreado) Close() error {
	conteudo.fechado = true
	return nil
}

type baixadorArquivoTeste struct {
	videoRecebido uuid.UUID
	tokenRecebido string
	nomeArquivo   string
	conteudo      *conteudoRastreado
	erroDevolvido error
}

func (baixador *baixadorArquivoTeste) Executar(contexto context.Context, identificadorVideo uuid.UUID, token string) (casosdeuso.ArquivoDownload, error) {
	baixador.videoRecebido, baixador.tokenRecebido = identificadorVideo, token
	if baixador.erroDevolvido != nil {
		return casosdeuso.ArquivoDownload{}, baixador.erroDevolvido
	}
	baixador.conteudo = &conteudoRastreado{Reader: strings.NewReader(conteudoZipTeste)}
	return casosdeuso.ArquivoDownload{
		NomeArquivo: baixador.nomeArquivo,
		Conteudo:    casosdeuso.ObjetoAberto{Conteudo: baixador.conteudo, TamanhoBytes: int64(len(conteudoZipTeste))},
	}, nil
}

func montarApiDownload(gerador *geradorLinkTeste, baixador *baixadorArquivoTeste) http.Handler {
	return montarApiComCasosDeUso(CasosDeUso{ReceberVideo: &receptorTeste{}, ListarVideos: &listadorTeste{}, GerarLinkDownload: gerador, BaixarArquivo: baixador}, 1)
}

func pedirLink(api http.Handler, identificadorVideo string, autenticado bool) *httptest.ResponseRecorder {
	requisicao := httptest.NewRequest(http.MethodPost, "/api/videos/"+identificadorVideo+"/link-download", nil)
	if autenticado {
		requisicao.Header.Set("Authorization", "Bearer "+tokenValidoTeste)
	}
	return executar(api, requisicao)
}

func TestGerarLinkDownloadHttp(t *testing.T) {
	t.Run("deve devolver a URL relativa com o token escapado e a expiracao, para o usuario do token", func(t *testing.T) {
		gerador := &geradorLinkTeste{}
		gravador := pedirLink(montarApiDownload(gerador, &baixadorArquivoTeste{}), identificadorVideoTeste.String(), true)
		if gravador.Code != http.StatusOK {
			t.Fatalf("status inesperado: %d %s", gravador.Code, gravador.Body.String())
		}
		var resposta linkDownloadResposta
		if erro := json.Unmarshal(gravador.Body.Bytes(), &resposta); erro != nil {
			t.Fatalf("ler resposta: %v", erro)
		}
		urlEsperada := "/api/videos/" + identificadorVideoTeste.String() + "/arquivo?token=" + url.QueryEscape(tokenDownloadTeste)
		if resposta.Url != urlEsperada || !resposta.ExpiraEm.Equal(momentoTeste.Add(5*time.Minute)) {
			t.Fatalf("resposta inesperada: %+v", resposta)
		}
		if gerador.usuarioRecebido != identidadeTeste.IdentificadorUsuario || gerador.videoRecebido != identificadorVideoTeste {
			t.Fatalf("usuario=%s video=%s", gerador.usuarioRecebido, gerador.videoRecebido)
		}
	})

	t.Run("deve exigir o token de acesso", func(t *testing.T) {
		conferirErro(t, pedirLink(montarApiDownload(&geradorLinkTeste{}, &baixadorArquivoTeste{}), identificadorVideoTeste.String(), false), http.StatusUnauthorized, codigoTokenInvalido)
	})

	t.Run("deve responder 404 ao identificador que nao e UUID", func(t *testing.T) {
		gerador := &geradorLinkTeste{}
		conferirErro(t, pedirLink(montarApiDownload(gerador, &baixadorArquivoTeste{}), "nao-e-uuid", true), http.StatusNotFound, codigoVideoNaoEncontrado)
		if gerador.videoRecebido != (uuid.UUID{}) {
			t.Fatal("o caso de uso nao devia ser chamado")
		}
	})

	casosErro := []struct {
		nome         string
		erro         error
		codigoStatus int
		codigo       string
	}{
		{"deve responder 404 ao video inexistente ou de outro usuario", dominio.ErroVideoNaoEncontrado, http.StatusNotFound, codigoVideoNaoEncontrado},
		{"deve responder 409 ao video que nao esta concluido", dominio.ErroVideoNaoConcluido, http.StatusConflict, codigoVideoNaoConcluido},
		{"deve responder 410 ao zip expirado", dominio.ErroArquivoExpirado, http.StatusGone, codigoArquivoExpirado},
		{"deve responder 500 a falha do banco", errors.New("banco fora do ar"), http.StatusInternalServerError, "ERRO_INTERNO"},
	}
	for _, caso := range casosErro {
		t.Run(caso.nome, func(t *testing.T) {
			api := montarApiDownload(&geradorLinkTeste{erroDevolvido: caso.erro}, &baixadorArquivoTeste{})
			conferirErro(t, pedirLink(api, identificadorVideoTeste.String(), true), caso.codigoStatus, caso.codigo)
		})
	}
}

func baixar(api http.Handler, caminho string) *httptest.ResponseRecorder {
	return executar(api, httptest.NewRequest(http.MethodGet, caminho, nil))
}

func TestBaixarArquivoHttp(t *testing.T) {
	caminhoArquivo := "/api/videos/" + identificadorVideoTeste.String() + "/arquivo?token=" + url.QueryEscape(tokenDownloadTeste)

	t.Run("deve transmitir o zip sem token de acesso, com tipo, tamanho e nome do arquivo, e fechar o conteudo", func(t *testing.T) {
		baixador := &baixadorArquivoTeste{nomeArquivo: "aula 01.zip"}
		gravador := baixar(montarApiDownload(&geradorLinkTeste{}, baixador), caminhoArquivo)
		if gravador.Code != http.StatusOK || gravador.Body.String() != conteudoZipTeste {
			t.Fatalf("status=%d corpo=%q", gravador.Code, gravador.Body.String())
		}
		cabecalhos := gravador.Header()
		if cabecalhos.Get("Content-Type") != "application/zip" || cabecalhos.Get("Content-Length") != "15" || cabecalhos.Get("Content-Disposition") != `attachment; filename="aula 01.zip"` {
			t.Fatalf("cabecalhos inesperados: %v", cabecalhos)
		}
		if baixador.tokenRecebido != tokenDownloadTeste || baixador.videoRecebido != identificadorVideoTeste || !baixador.conteudo.fechado {
			t.Fatalf("token=%q video=%s fechado=%v", baixador.tokenRecebido, baixador.videoRecebido, baixador.conteudo.fechado)
		}
	})

	t.Run("deve responder ao HEAD com os cabecalhos do zip, sem corpo, e fechar o conteudo", func(t *testing.T) {
		baixador := &baixadorArquivoTeste{nomeArquivo: "aula 01.zip"}
		gravador := executar(montarApiDownload(&geradorLinkTeste{}, baixador), httptest.NewRequest(http.MethodHead, caminhoArquivo, nil))
		if gravador.Code != http.StatusOK || gravador.Body.Len() != 0 || gravador.Header().Get("Content-Length") != "15" || !baixador.conteudo.fechado {
			t.Fatalf("status=%d corpo=%q cabecalhos=%v fechado=%v", gravador.Code, gravador.Body.String(), gravador.Header(), baixador.conteudo.fechado)
		}
	})

	t.Run("deve codificar no Content-Disposition o nome com acento e aspas, sem quebrar o cabecalho", func(t *testing.T) {
		nomeArquivo := "aula \"técnica\"\r\nX-Injetado: sim.zip"
		gravador := baixar(montarApiDownload(&geradorLinkTeste{}, &baixadorArquivoTeste{nomeArquivo: nomeArquivo}), caminhoArquivo)
		disposicao := gravador.Header().Get("Content-Disposition")
		_, parametros, erro := mime.ParseMediaType(disposicao)
		if erro != nil || strings.ContainsAny(disposicao, "\r\n") || gravador.Header().Get("X-Injetado") != "" {
			t.Fatalf("cabecalho inseguro: %q erro=%v", disposicao, erro)
		}
		if parametros["filename"] == "" {
			t.Fatalf("o nome devia sobreviver codificado: %q", disposicao)
		}
	})

	casosErro := []struct {
		nome         string
		erro         error
		codigoStatus int
		codigo       string
	}{
		{"deve responder 403 ao link invalido", casosdeuso.ErroLinkInvalido, http.StatusForbidden, codigoLinkInvalido},
		{"deve responder 410 ao zip expirado", dominio.ErroArquivoExpirado, http.StatusGone, codigoArquivoExpirado},
		{"deve responder 500 a falha do armazenamento", errors.New("armazenamento fora do ar"), http.StatusInternalServerError, "ERRO_INTERNO"},
	}
	for _, caso := range casosErro {
		t.Run(caso.nome, func(t *testing.T) {
			api := montarApiDownload(&geradorLinkTeste{}, &baixadorArquivoTeste{erroDevolvido: caso.erro})
			conferirErro(t, baixar(api, caminhoArquivo), caso.codigoStatus, caso.codigo)
		})
	}

	t.Run("deve responder 403 ao identificador que nao e UUID, sem chamar o caso de uso", func(t *testing.T) {
		baixador := &baixadorArquivoTeste{}
		conferirErro(t, baixar(montarApiDownload(&geradorLinkTeste{}, baixador), "/api/videos/nao-e-uuid/arquivo?token=x"), http.StatusForbidden, codigoLinkInvalido)
		if baixador.tokenRecebido != "" {
			t.Fatal("o caso de uso nao devia ser chamado")
		}
	})

	t.Run("deve exigir o token de acesso nos outros metodos da rota do arquivo", func(t *testing.T) {
		api := montarApiDownload(&geradorLinkTeste{}, &baixadorArquivoTeste{})
		conferirErro(t, executar(api, httptest.NewRequest(http.MethodDelete, caminhoArquivo, nil)), http.StatusUnauthorized, codigoTokenInvalido)
	})
}
