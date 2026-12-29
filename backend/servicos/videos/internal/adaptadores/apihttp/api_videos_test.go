package apihttp

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/respostahttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/tokenacesso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const (
	tokenValidoTeste         = "token-valido"
	tamanhoMaximoVideoTeste  = 2 << 20
	prazoRetencaoTeste       = 168 * time.Hour
	conteudoVideoTeste       = "conteudo do video"
	nomeArquivoTeste         = "aula 01.mp4"
	esperaMaximaEnvioTravado = 5 * time.Second
)

var (
	identidadeTeste = tokenacesso.Identidade{
		IdentificadorUsuario: uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30"),
		NomeUsuario:          "ana",
		Email:                "ana@exemplo.com",
	}
	momentoTeste = time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
)

type validadorTeste struct{}

func (validadorTeste) Validar(token string) (tokenacesso.Identidade, error) {
	if token != tokenValidoTeste {
		return tokenacesso.Identidade{}, tokenacesso.ErroTokenInvalido
	}
	return identidadeTeste, nil
}

type verificadorSaudavel struct{}

func (verificadorSaudavel) PingContext(context.Context) error { return nil }

// receptorTeste guarda o pedido e le o conteudo inteiro, como o armazenamento faria.
type receptorTeste struct {
	pedidoRecebido   casosdeuso.PedidoEnvio
	conteudoRecebido string
	erroDevolvido    error
	liberarEnvio     chan struct{}
	envioIniciado    chan struct{}
}

func (receptor *receptorTeste) Executar(contexto context.Context, pedido casosdeuso.PedidoEnvio) (dominio.Video, error) {
	if receptor.envioIniciado != nil {
		close(receptor.envioIniciado)
		<-receptor.liberarEnvio
	}
	conteudo, erro := io.ReadAll(pedido.Conteudo)
	if erro != nil {
		return dominio.Video{}, erro
	}
	receptor.pedidoRecebido, receptor.conteudoRecebido = pedido, string(conteudo)
	if receptor.erroDevolvido != nil {
		return dominio.Video{}, receptor.erroDevolvido
	}
	identificador := uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f31")
	video := dominio.NovoVideoRecebido(identificador, pedido.Dono, pedido.NomeArquivo, int64(len(conteudo)), "videos/x.mp4", momentoTeste)
	video.CodigoEnvio = pedido.CodigoEnvio
	return video, nil
}

type listadorTeste struct {
	usuarioConsultado uuid.UUID
	videos            []dominio.Video
	erroDevolvido     error
}

func (listador *listadorTeste) Executar(contexto context.Context, identificadorUsuario uuid.UUID) ([]dominio.Video, error) {
	listador.usuarioConsultado = identificadorUsuario
	return listador.videos, listador.erroDevolvido
}

func montarApi(receptor *receptorTeste, listador *listadorTeste, maximoEnviosSimultaneos int) http.Handler {
	return montarApiComCasosDeUso(CasosDeUso{
		ReceberVideo:      receptor,
		ListarVideos:      listador,
		GerarLinkDownload: &geradorLinkTeste{},
		BaixarArquivo:     &baixadorArquivoTeste{},
	}, maximoEnviosSimultaneos)
}

func montarApiComCasosDeUso(casosDeUso CasosDeUso, maximoEnviosSimultaneos int) http.Handler {
	registrador := slog.New(slog.DiscardHandler)
	api := NovaApiVideos(casosDeUso, validadorTeste{}, verificadorSaudavel{}, respostahttp.NovoEscritor(registrador), Configuracao{
		TamanhoMaximoVideoBytes: tamanhoMaximoVideoTeste,
		MaximoEnviosSimultaneos: maximoEnviosSimultaneos,
		PrazoRetencao:           prazoRetencaoTeste,
	})
	return api.Rotas(metricas.NovoRegistro(), registrador)
}

type parteFormulario struct {
	campo, nomeArquivo, conteudo string
}

func montarEnvio(t *testing.T, partes ...parteFormulario) *http.Request {
	t.Helper()
	var corpo bytes.Buffer
	escritorFormulario := multipart.NewWriter(&corpo)
	for _, parte := range partes {
		var destino io.Writer
		var erro error
		if parte.nomeArquivo == "" {
			destino, erro = escritorFormulario.CreateFormField(parte.campo)
		} else {
			destino, erro = escritorFormulario.CreateFormFile(parte.campo, parte.nomeArquivo)
		}
		if erro != nil {
			t.Fatalf("montar parte: %v", erro)
		}
		if _, erro := io.WriteString(destino, parte.conteudo); erro != nil {
			t.Fatalf("escrever parte: %v", erro)
		}
	}
	if erro := escritorFormulario.Close(); erro != nil {
		t.Fatalf("fechar formulario: %v", erro)
	}
	requisicao := httptest.NewRequest(http.MethodPost, "/api/videos", &corpo)
	requisicao.Header.Set("Content-Type", escritorFormulario.FormDataContentType())
	requisicao.Header.Set("Authorization", "Bearer "+tokenValidoTeste)
	return requisicao
}

func executar(manipulador http.Handler, requisicao *http.Request) *httptest.ResponseRecorder {
	gravador := httptest.NewRecorder()
	manipulador.ServeHTTP(gravador, requisicao)
	return gravador
}

func lerCorpoErro(t *testing.T, gravador *httptest.ResponseRecorder) respostahttp.CorpoErro {
	t.Helper()
	var corpo respostahttp.CorpoErro
	if erro := json.Unmarshal(gravador.Body.Bytes(), &corpo); erro != nil {
		t.Fatalf("ler corpo de erro %q: %v", gravador.Body.String(), erro)
	}
	return corpo
}

func conferirErro(t *testing.T, gravador *httptest.ResponseRecorder, codigoStatus int, codigo string) respostahttp.CorpoErro {
	t.Helper()
	corpo := lerCorpoErro(t, gravador)
	if gravador.Code != codigoStatus || corpo.Codigo != codigo || corpo.Mensagem == "" {
		t.Fatalf("esperava %d %s, recebeu %d %+v", codigoStatus, codigo, gravador.Code, corpo)
	}
	return corpo
}

func TestMetricasHttp(t *testing.T) {
	api := montarApi(&receptorTeste{}, &listadorTeste{}, 1)
	comToken := httptest.NewRequest(http.MethodGet, "/api/videos", nil)
	comToken.Header.Set("Authorization", "Bearer "+tokenValidoTeste)
	executar(api, comToken)
	executar(api, httptest.NewRequest(http.MethodGet, "/api/videos", nil))
	metricasColetadas := executar(api, httptest.NewRequest(http.MethodGet, "/metricas", nil)).Body.String()

	t.Run("deve identificar a rota protegida, mesmo com a requisicao copiada (RL12)", func(t *testing.T) {
		if !strings.Contains(metricasColetadas, `_count{rota="GET /api/videos",status="200"} 1`) {
			t.Fatalf("metricas inesperadas:\n%s", metricasColetadas)
		}
	})
	t.Run("deve contar a parte o pedido sem token", func(t *testing.T) {
		if !strings.Contains(metricasColetadas, `_count{rota="nao identificada",status="401"} 1`) {
			t.Fatalf("metricas inesperadas:\n%s", metricasColetadas)
		}
	})
}

func TestExigenciaDoToken(t *testing.T) {
	api := montarApi(&receptorTeste{}, &listadorTeste{}, 1)
	casos := []struct {
		nome, autorizacao string
	}{
		{"deve recusar a requisicao sem token", ""},
		{"deve recusar um token invalido", "Bearer outro-token"},
		{"deve recusar um esquema que nao e Bearer", "Basic " + tokenValidoTeste},
		{"deve recusar o esquema sem o token", "Bearer"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			requisicao := httptest.NewRequest(http.MethodGet, "/api/videos", nil)
			if caso.autorizacao != "" {
				requisicao.Header.Set("Authorization", caso.autorizacao)
			}
			gravador := executar(api, requisicao)
			conferirErro(t, gravador, http.StatusUnauthorized, codigoTokenInvalido)
			if gravador.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("esperava WWW-Authenticate: Bearer, recebeu %q", gravador.Header().Get("WWW-Authenticate"))
			}
		})
	}

	t.Run("deve aceitar o esquema Bearer em qualquer caixa", func(t *testing.T) {
		requisicao := httptest.NewRequest(http.MethodGet, "/api/videos", nil)
		requisicao.Header.Set("Authorization", "bearer "+tokenValidoTeste)
		if gravador := executar(api, requisicao); gravador.Code != http.StatusOK {
			t.Fatalf("esperava 200, recebeu %d", gravador.Code)
		}
	})

	t.Run("deve exigir o token tambem nas rotas que nao existem", func(t *testing.T) {
		conferirErro(t, executar(api, httptest.NewRequest(http.MethodGet, "/api/qualquer", nil)), http.StatusUnauthorized, codigoTokenInvalido)
	})

	t.Run("deve responder 404 a rota inexistente quando o token e valido", func(t *testing.T) {
		requisicao := httptest.NewRequest(http.MethodDelete, "/api/videos", nil)
		requisicao.Header.Set("Authorization", "Bearer "+tokenValidoTeste)
		conferirErro(t, executar(api, requisicao), http.StatusNotFound, respostahttp.CodigoNaoEncontrado)
	})

	t.Run("deve deixar a rota de saude publica", func(t *testing.T) {
		if gravador := executar(api, httptest.NewRequest(http.MethodGet, "/saude", nil)); gravador.Code != http.StatusOK {
			t.Fatalf("esperava 200, recebeu %d", gravador.Code)
		}
	})
}

func TestEnviarVideo(t *testing.T) {
	t.Run("deve responder 202 com o video e passar o dono do token, o nome e o conteudo", func(t *testing.T) {
		receptor := &receptorTeste{}
		gravador := executar(montarApi(receptor, &listadorTeste{}, 1), montarEnvio(t,
			parteFormulario{campo: "descricao", conteudo: "ignorado"},
			parteFormulario{campo: campoArquivo, nomeArquivo: nomeArquivoTeste, conteudo: conteudoVideoTeste},
		))
		if gravador.Code != http.StatusAccepted {
			t.Fatalf("esperava 202, recebeu %d: %s", gravador.Code, gravador.Body.String())
		}
		donoEsperado := dominio.Dono{IdentificadorUsuario: identidadeTeste.IdentificadorUsuario, NomeUsuario: identidadeTeste.NomeUsuario, Email: identidadeTeste.Email}
		if receptor.pedidoRecebido.Dono != donoEsperado || receptor.pedidoRecebido.NomeArquivo != nomeArquivoTeste || receptor.conteudoRecebido != conteudoVideoTeste {
			t.Fatalf("pedido inesperado: %+v conteudo=%q", receptor.pedidoRecebido, receptor.conteudoRecebido)
		}
		esperado := `{"id":"0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f31","codigoEnvio":null,"nomeArquivo":"aula 01.mp4","tamanhoBytes":17,"status":"RECEBIDO",` +
			`"quantidadeFrames":null,"mensagemErro":null,"recebidoEm":"2026-12-20T15:00:00Z","atualizadoEm":"2026-12-20T15:00:00Z",` +
			`"disponivelAte":null,"arquivoExpirado":false}`
		if gravador.Body.String() != esperado {
			t.Fatalf("corpo inesperado:\n%s\nesperava:\n%s", gravador.Body.String(), esperado)
		}
	})

	t.Run("deve passar o codigo do envio e devolve-lo no video", func(t *testing.T) {
		receptor := &receptorTeste{}
		requisicao := montarEnvio(t, parteFormulario{campo: campoArquivo, nomeArquivo: nomeArquivoTeste, conteudo: conteudoVideoTeste})
		codigoEnvio := uuid.New()
		requisicao.Header.Set(cabecalhoCodigoEnvio, codigoEnvio.String())
		gravador := executar(montarApi(receptor, &listadorTeste{}, 1), requisicao)
		if receptor.pedidoRecebido.CodigoEnvio != codigoEnvio || !strings.Contains(gravador.Body.String(), `"codigoEnvio":"`+codigoEnvio.String()+`"`) {
			t.Fatalf("esperava o codigo %s: pedido %+v, resposta %s", codigoEnvio, receptor.pedidoRecebido, gravador.Body.String())
		}
	})

	t.Run("deve recusar com CODIGO_ENVIO_INVALIDO um codigo que nao e um UUID", func(t *testing.T) {
		requisicao := montarEnvio(t, parteFormulario{campo: campoArquivo, nomeArquivo: nomeArquivoTeste, conteudo: conteudoVideoTeste})
		requisicao.Header.Set(cabecalhoCodigoEnvio, "qualquer coisa")
		conferirErro(t, executar(montarApi(&receptorTeste{}, &listadorTeste{}, 1), requisicao), http.StatusBadRequest, codigoCodigoEnvioInvalido)
	})

	t.Run("deve devolver as aspas do nome, que o navegador manda como %22, sem mexer no resto", func(t *testing.T) {
		receptor := &receptorTeste{}
		executar(montarApi(receptor, &listadorTeste{}, 1), montarEnvio(t, parteFormulario{campo: campoArquivo, nomeArquivo: "férias %22duplas%22 50%2e.mp4", conteudo: conteudoVideoTeste}))
		if receptor.pedidoRecebido.NomeArquivo != `férias "duplas" 50%2e.mp4` {
			t.Fatalf("nome inesperado: %q", receptor.pedidoRecebido.NomeArquivo)
		}
	})

	casosArquivoAusente := []struct {
		nome       string
		requisicao func(t *testing.T) *http.Request
	}{
		{"deve recusar com ARQUIVO_AUSENTE um corpo que nao e multipart", func(t *testing.T) *http.Request {
			requisicao := httptest.NewRequest(http.MethodPost, "/api/videos", strings.NewReader("{}"))
			requisicao.Header.Set("Content-Type", "application/json")
			requisicao.Header.Set("Authorization", "Bearer "+tokenValidoTeste)
			return requisicao
		}},
		{"deve recusar com ARQUIVO_AUSENTE um formulario sem o campo arquivo", func(t *testing.T) *http.Request {
			return montarEnvio(t, parteFormulario{campo: "outro", nomeArquivo: nomeArquivoTeste, conteudo: conteudoVideoTeste})
		}},
		{"deve recusar com ARQUIVO_AUSENTE o campo arquivo sem nenhum arquivo escolhido", func(t *testing.T) *http.Request {
			return montarEnvio(t, parteFormulario{campo: campoArquivo, conteudo: ""})
		}},
	}
	for _, caso := range casosArquivoAusente {
		t.Run(caso.nome, func(t *testing.T) {
			receptor := &receptorTeste{}
			conferirErro(t, executar(montarApi(receptor, &listadorTeste{}, 1), caso.requisicao(t)), http.StatusBadRequest, codigoArquivoAusente)
			if receptor.pedidoRecebido.NomeArquivo != "" {
				t.Fatal("o caso de uso nao devia ser chamado")
			}
		})
	}

	casosErroCasoDeUso := []struct {
		nome         string
		erro         error
		codigoStatus int
		codigo       string
		mensagem     string
	}{
		{"deve responder 415 ao formato nao aceito", dominio.ErroFormatoNaoAceito, http.StatusUnsupportedMediaType, codigoFormatoNaoAceito,
			"Envie um vídeo .mp4, .avi, .mov, .mkv, .wmv, .flv ou .webm."},
		{"deve responder 415, com outro texto, ao arquivo vazio ou que nao e um video", dominio.ErroConteudoInesperado, http.StatusUnsupportedMediaType, codigoFormatoNaoAceito,
			"O arquivo está vazio, danificado ou não é um vídeo do formato indicado no nome."},
		{"deve responder 413 ao arquivo acima do limite", dominio.ErroArquivoMuitoGrande, http.StatusRequestEntityTooLarge, codigoArquivoMuitoGrande,
			"O vídeo excede o limite de 2 MB."},
		{"deve responder 500 sem detalhes a uma falha de infraestrutura", errors.New("banco fora do ar"), http.StatusInternalServerError, respostahttp.CodigoErroInterno,
			"Ocorreu um erro inesperado. Tente novamente em instantes."},
	}
	for _, caso := range casosErroCasoDeUso {
		t.Run(caso.nome, func(t *testing.T) {
			receptor := &receptorTeste{erroDevolvido: caso.erro}
			gravador := executar(montarApi(receptor, &listadorTeste{}, 1), montarEnvio(t, parteFormulario{campo: campoArquivo, nomeArquivo: nomeArquivoTeste, conteudo: conteudoVideoTeste}))
			if corpo := conferirErro(t, gravador, caso.codigoStatus, caso.codigo); corpo.Mensagem != caso.mensagem {
				t.Fatalf("mensagem inesperada: %q", corpo.Mensagem)
			}
		})
	}

	t.Run("deve responder 413 quando o corpo passa do limite antes do arquivo", func(t *testing.T) {
		receptor := &receptorTeste{}
		partes := parteFormulario{campo: "enchimento", conteudo: strings.Repeat("x", tamanhoMaximoVideoTeste+margemCorpoMultipartBytes)}
		conferirErro(t, executar(montarApi(receptor, &listadorTeste{}, 1), montarEnvio(t, partes, parteFormulario{campo: campoArquivo, nomeArquivo: nomeArquivoTeste, conteudo: conteudoVideoTeste})),
			http.StatusRequestEntityTooLarge, codigoArquivoMuitoGrande)
	})

	t.Run("deve responder 503 com Retry-After quando todas as vagas de envio estao ocupadas, e liberar a vaga ao fim", func(t *testing.T) {
		receptorTravado := &receptorTeste{envioIniciado: make(chan struct{}), liberarEnvio: make(chan struct{})}
		api := montarApi(receptorTravado, &listadorTeste{}, 1)
		primeiroTerminou := make(chan int, 1)
		go func() {
			primeiroTerminou <- executar(api, montarEnvio(t, parteFormulario{campo: campoArquivo, nomeArquivo: nomeArquivoTeste, conteudo: conteudoVideoTeste})).Code
		}()
		aguardarCanal(t, receptorTravado.envioIniciado)

		gravador := executar(api, montarEnvio(t, parteFormulario{campo: campoArquivo, nomeArquivo: nomeArquivoTeste, conteudo: conteudoVideoTeste}))
		conferirErro(t, gravador, http.StatusServiceUnavailable, codigoServicoSaturado)
		if gravador.Header().Get("Retry-After") != "5" {
			t.Fatalf("esperava Retry-After 5, recebeu %q", gravador.Header().Get("Retry-After"))
		}

		close(receptorTravado.liberarEnvio)
		if codigo := <-primeiroTerminou; codigo != http.StatusAccepted {
			t.Fatalf("o primeiro envio devia terminar com 202, terminou com %d", codigo)
		}
		receptorTravado.envioIniciado = nil
		if codigo := executar(api, montarEnvio(t, parteFormulario{campo: campoArquivo, nomeArquivo: nomeArquivoTeste, conteudo: conteudoVideoTeste})).Code; codigo != http.StatusAccepted {
			t.Fatalf("a vaga devia ter sido liberada, recebeu %d", codigo)
		}
	})
}

func aguardarCanal(t *testing.T, canal <-chan struct{}) {
	t.Helper()
	select {
	case <-canal:
	case <-time.After(esperaMaximaEnvioTravado):
		t.Fatal("o envio nao comecou a tempo")
	}
}

func TestListarVideos(t *testing.T) {
	requisicaoListagem := func() *http.Request {
		requisicao := httptest.NewRequest(http.MethodGet, "/api/videos", nil)
		requisicao.Header.Set("Authorization", "Bearer "+tokenValidoTeste)
		return requisicao
	}

	t.Run("deve listar os videos do usuario do token com os campos de cada status", func(t *testing.T) {
		dono := dominio.Dono{IdentificadorUsuario: identidadeTeste.IdentificadorUsuario}
		concluido := dominio.NovoVideoRecebido(uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f32"), dono, "a.mp4", 10, "videos/a.mp4", momentoTeste)
		if _, erro := concluido.MarcarConcluido("zips/a.zip", 245, momentoTeste.Add(time.Hour)); erro != nil {
			t.Fatal(erro)
		}
		comErro := dominio.NovoVideoRecebido(uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f33"), dono, "b.avi", 20, "videos/b.avi", momentoTeste)
		if _, erro := comErro.MarcarErro(dominio.MotivoVideoIlegivel, momentoTeste.Add(time.Minute)); erro != nil {
			t.Fatal(erro)
		}
		comErro.ArquivosExpiradosEm = momentoTeste.Add(prazoRetencaoTeste + time.Hour)
		listador := &listadorTeste{videos: []dominio.Video{concluido, comErro}}

		gravador := executar(montarApi(&receptorTeste{}, listador, 1), requisicaoListagem())
		esperado := `{"videos":[` +
			`{"id":"0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f32","codigoEnvio":null,"nomeArquivo":"a.mp4","tamanhoBytes":10,"status":"CONCLUIDO","quantidadeFrames":245,` +
			`"mensagemErro":null,"recebidoEm":"2026-12-20T15:00:00Z","atualizadoEm":"2026-12-20T16:00:00Z","disponivelAte":"2026-12-27T16:00:00Z","arquivoExpirado":false},` +
			`{"id":"0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f33","codigoEnvio":null,"nomeArquivo":"b.avi","tamanhoBytes":20,"status":"ERRO","quantidadeFrames":null,` +
			`"mensagemErro":"` + dominio.MotivoVideoIlegivel.Mensagem() + `","recebidoEm":"2026-12-20T15:00:00Z","atualizadoEm":"2026-12-20T15:01:00Z",` +
			`"disponivelAte":"2026-12-27T15:01:00Z","arquivoExpirado":true}]}`
		if gravador.Code != http.StatusOK || gravador.Body.String() != esperado || listador.usuarioConsultado != identidadeTeste.IdentificadorUsuario {
			t.Fatalf("resposta inesperada %d:\n%s\nesperava:\n%s", gravador.Code, gravador.Body.String(), esperado)
		}
	})

	t.Run("deve devolver uma lista vazia, e nao null, para o usuario sem videos", func(t *testing.T) {
		if gravador := executar(montarApi(&receptorTeste{}, &listadorTeste{}, 1), requisicaoListagem()); gravador.Body.String() != `{"videos":[]}` {
			t.Fatalf("corpo inesperado: %s", gravador.Body.String())
		}
	})

	t.Run("deve responder 500 quando a listagem falha", func(t *testing.T) {
		listador := &listadorTeste{erroDevolvido: errors.New("banco fora do ar")}
		conferirErro(t, executar(montarApi(&receptorTeste{}, listador, 1), requisicaoListagem()), http.StatusInternalServerError, respostahttp.CodigoErroInterno)
	})
}
