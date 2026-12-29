// Package pontaaponta testa o fluxo do video com os servicos ja rodando (docker compose), pelo
// HTTP: o cadastro real na autenticacao, o servico de videos, o processador, com o ffmpeg, e a
// notificacao, com o e-mail lido no Mailpit. O banco, o RabbitMQ e o armazenamento so sao
// acessados direto para conferir ou simular o que a API nao mostra. Sem as variaveis abaixo, os
// testes sao pulados.
package pontaaponta

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/bancodedados"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
)

const (
	variavelUrlVideos       = "URL_SERVICO_VIDEOS"
	variavelUrlAutenticacao = "URL_SERVICO_AUTENTICACAO"
	variavelUrlBanco        = "URL_BANCO_TESTES"
	variavelUrlRabbitMq     = "URL_RABBITMQ_TESTES"
	variavelArmazenamento   = "ENDERECO_ARMAZENAMENTO_TESTES"
	variavelUrlMailpit      = "URL_MAILPIT_TESTES"
	bucketArmazenamento     = "fiapx-arquivos"
	exchangeMensagensMortas = "fiapx.mensagens-mortas"
	senhaTeste              = "uma frase longa e facil de lembrar"
	tempoMaximoRequisicao   = 30 * time.Second
	// A outbox publica a cada 1 s e o video de teste processa em menos de 1 s: 20 s sobram mesmo
	// num runner lento.
	tempoMaximoEspera      = 20 * time.Second
	intervaloVerificacao   = 200 * time.Millisecond
	tamanhoSufixoNomeBytes = 6
)

// videoTresSegundos e um mp4 real, gerado com a fonte testsrc do ffmpeg (64x48, 3 s): rende 3 frames.
//
//go:embed testdata/video_tres_segundos.mp4
var videoTresSegundos []byte

// videoIlegivel tem so a caixa ftyp, a assinatura que o envio confere (RL07): passa no envio, e o
// ffprobe o recusa no processamento (RL08).
var videoIlegivel = append([]byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isomiso2"), bytes.Repeat([]byte{0}, 64)...)

type ambientePontaAPonta struct {
	urlVideos       string
	urlAutenticacao string
	urlMailpit      string
	banco           *sql.DB
	conexao         *mensageria.Conexao
	armazenamento   *armazenamento.Armazenamento
	cliente         *http.Client
}

type respostaHttp struct {
	codigoStatus int
	corpo        []byte
	cabecalhos   http.Header
}

type videoResposta struct {
	Identificador    uuid.UUID  `json:"id"`
	NomeArquivo      string     `json:"nomeArquivo"`
	TamanhoBytes     int64      `json:"tamanhoBytes"`
	Status           string     `json:"status"`
	QuantidadeFrames *int       `json:"quantidadeFrames"`
	MensagemErro     *string    `json:"mensagemErro"`
	DisponivelAte    *time.Time `json:"disponivelAte"`
	ArquivoExpirado  bool       `json:"arquivoExpirado"`
}

func prepararAmbiente(t *testing.T) ambientePontaAPonta {
	t.Helper()
	urlVideos, urlAutenticacao := os.Getenv(variavelUrlVideos), os.Getenv(variavelUrlAutenticacao)
	urlBanco, urlRabbitMq := os.Getenv(variavelUrlBanco), os.Getenv(variavelUrlRabbitMq)
	enderecoArmazenamento, urlMailpit := os.Getenv(variavelArmazenamento), os.Getenv(variavelUrlMailpit)
	if urlVideos == "" || urlAutenticacao == "" || urlBanco == "" || urlRabbitMq == "" || enderecoArmazenamento == "" || urlMailpit == "" {
		t.Skipf("defina %s, %s, %s, %s, %s e %s (e as chaves do .env) para rodar os testes ponta a ponta",
			variavelUrlVideos, variavelUrlAutenticacao, variavelUrlBanco, variavelUrlRabbitMq, variavelArmazenamento, variavelUrlMailpit)
	}
	contexto := context.Background()
	armazenamentoObjetos, erro := armazenamento.Conectar(contexto, armazenamento.Configuracao{
		Endereco:     enderecoArmazenamento,
		ChaveAcesso:  os.Getenv("CHAVE_ACESSO_ARMAZENAMENTO"),
		ChaveSecreta: os.Getenv("CHAVE_SECRETA_ARMAZENAMENTO"),
		Bucket:       bucketArmazenamento,
	})
	if erro != nil {
		t.Fatalf("conectar ao armazenamento: %v", erro)
	}
	banco, erro := bancodedados.Abrir(contexto, urlBanco)
	if erro != nil {
		t.Fatalf("abrir o banco: %v", erro)
	}
	conexao, erro := mensageria.Conectar(contexto, urlRabbitMq, slog.New(slog.DiscardHandler))
	if erro != nil {
		t.Fatalf("conectar ao RabbitMQ: %v", erro)
	}
	t.Cleanup(func() {
		if erro := conexao.Fechar(contexto); erro != nil {
			t.Errorf("fechar a conexao: %v", erro)
		}
		if erro := banco.Close(); erro != nil {
			t.Errorf("fechar o banco: %v", erro)
		}
	})
	return ambientePontaAPonta{
		urlVideos: urlVideos, urlAutenticacao: urlAutenticacao, urlMailpit: urlMailpit, banco: banco, conexao: conexao, armazenamento: armazenamentoObjetos,
		cliente: &http.Client{Timeout: tempoMaximoRequisicao},
	}
}

func (ambiente ambientePontaAPonta) enviarRequisicao(t *testing.T, requisicao *http.Request) respostaHttp {
	t.Helper()
	resposta, erro := ambiente.executarRequisicao(requisicao)
	if erro != nil {
		t.Fatalf("enviar %s %s: %v", requisicao.Method, requisicao.URL.Path, erro)
	}
	return resposta
}

func (ambiente ambientePontaAPonta) executarRequisicao(requisicao *http.Request) (respostaHttp, error) {
	resposta, erro := ambiente.cliente.Do(requisicao)
	if erro != nil {
		return respostaHttp{}, erro
	}
	corpo, erro := io.ReadAll(resposta.Body)
	if erro := errors.Join(erro, resposta.Body.Close()); erro != nil {
		return respostaHttp{}, fmt.Errorf("ler a resposta: %w", erro)
	}
	return respostaHttp{codigoStatus: resposta.StatusCode, corpo: corpo, cabecalhos: resposta.Header}, nil
}

// entrarComUsuarioNovo cadastra um usuario unico e devolve o token do login, como a pagina faria.
func (ambiente ambientePontaAPonta) entrarComUsuarioNovo(t *testing.T) string {
	t.Helper()
	sufixo := make([]byte, tamanhoSufixoNomeBytes)
	if _, erro := rand.Read(sufixo); erro != nil {
		t.Fatalf("gerar sufixo: %v", erro)
	}
	nomeUsuario := "teste." + hex.EncodeToString(sufixo)
	cadastro := `{"nomeUsuario":"` + nomeUsuario + `","email":"` + nomeUsuario + `@exemplo.com","senha":"` + senhaTeste + `"}`
	resposta := ambiente.enviarJson(t, ambiente.urlAutenticacao+"/api/autenticacao/cadastro", cadastro)
	var tokenAcesso struct {
		Token string `json:"token"`
	}
	if erro := json.Unmarshal(resposta.corpo, &tokenAcesso); erro != nil || tokenAcesso.Token == "" {
		t.Fatalf("cadastro: %d %s %v", resposta.codigoStatus, resposta.corpo, erro)
	}
	return tokenAcesso.Token
}

func (ambiente ambientePontaAPonta) enviarJson(t *testing.T, url string, corpo string) respostaHttp {
	t.Helper()
	requisicao, erro := http.NewRequest(http.MethodPost, url, strings.NewReader(corpo))
	if erro != nil {
		t.Fatalf("montar requisicao: %v", erro)
	}
	requisicao.Header.Set("Content-Type", "application/json")
	return ambiente.enviarRequisicao(t, requisicao)
}

func (ambiente ambientePontaAPonta) enviarVideo(t *testing.T, token string, nomeArquivo string, conteudo []byte) respostaHttp {
	t.Helper()
	requisicao, erro := ambiente.montarEnvio(token, uuid.New(), nomeArquivo, conteudo)
	if erro != nil {
		t.Fatalf("montar o envio: %v", erro)
	}
	return ambiente.enviarRequisicao(t, requisicao)
}

func (ambiente ambientePontaAPonta) montarEnvio(token string, codigoEnvio uuid.UUID, nomeArquivo string, conteudo []byte) (*http.Request, error) {
	var corpo bytes.Buffer
	escritorFormulario := multipart.NewWriter(&corpo)
	parte, erro := escritorFormulario.CreateFormFile("arquivo", nomeArquivo)
	if erro != nil {
		return nil, fmt.Errorf("montar o formulario: %w", erro)
	}
	if _, erro := parte.Write(conteudo); erro != nil {
		return nil, fmt.Errorf("escrever o arquivo: %w", erro)
	}
	if erro := escritorFormulario.Close(); erro != nil {
		return nil, fmt.Errorf("fechar o formulario: %w", erro)
	}
	requisicao, erro := http.NewRequest(http.MethodPost, ambiente.urlVideos+"/api/videos", &corpo)
	if erro != nil {
		return nil, fmt.Errorf("montar a requisicao: %w", erro)
	}
	requisicao.Header.Set("Content-Type", escritorFormulario.FormDataContentType())
	requisicao.Header.Set("Authorization", "Bearer "+token)
	requisicao.Header.Set("Codigo-Envio", codigoEnvio.String())
	return requisicao, nil
}

// enviarVideoAceito devolve o video do 202.
func (ambiente ambientePontaAPonta) enviarVideoAceito(t *testing.T, token string, nomeArquivo string, conteudo []byte) videoResposta {
	t.Helper()
	resposta := ambiente.enviarVideo(t, token, nomeArquivo, conteudo)
	var video videoResposta
	if resposta.codigoStatus != http.StatusAccepted || json.Unmarshal(resposta.corpo, &video) != nil {
		t.Fatalf("esperava 202 com o video, recebeu %d %s", resposta.codigoStatus, resposta.corpo)
	}
	return video
}

func (ambiente ambientePontaAPonta) listarVideos(t *testing.T, token string) []videoResposta {
	t.Helper()
	requisicao, erro := http.NewRequest(http.MethodGet, ambiente.urlVideos+"/api/videos", nil)
	if erro != nil {
		t.Fatalf("montar requisicao: %v", erro)
	}
	requisicao.Header.Set("Authorization", "Bearer "+token)
	resposta := ambiente.enviarRequisicao(t, requisicao)
	var listagem struct {
		Videos []videoResposta `json:"videos"`
	}
	if resposta.codigoStatus != http.StatusOK || json.Unmarshal(resposta.corpo, &listagem) != nil {
		t.Fatalf("esperava 200 com a listagem, recebeu %d %s", resposta.codigoStatus, resposta.corpo)
	}
	return listagem.Videos
}

// aguardarVideo consulta a listagem, como a pagina faz, ate o video satisfazer a condicao.
func (ambiente ambientePontaAPonta) aguardarVideo(t *testing.T, token string, identificador uuid.UUID, condicao func(videoResposta) bool) videoResposta {
	t.Helper()
	var ultimo videoResposta
	aguardar(t, func() bool {
		for _, video := range ambiente.listarVideos(t, token) {
			if video.Identificador == identificador {
				ultimo = video
				return condicao(video)
			}
		}
		return false
	}, func() string {
		return "o video nao chegou ao estado esperado; ultimo: " + string(converterParaJson(ultimo))
	})
	return ultimo
}

func (ambiente ambientePontaAPonta) aguardarStatus(t *testing.T, token string, identificador uuid.UUID, status string) videoResposta {
	t.Helper()
	return ambiente.aguardarVideo(t, token, identificador, func(listado videoResposta) bool { return listado.Status == status })
}

func montarChaveOriginal(identificador uuid.UUID) string {
	return "videos/" + identificador.String() + ".mp4"
}

// registrarVideoForaDaFila copia um video do usuario direto no banco, como RECEBIDO e sem o evento
// video.enviado: o processador nunca o ve, e o teste simula sozinho o que acontece com ele.
func (ambiente ambientePontaAPonta) registrarVideoForaDaFila(t *testing.T, modelo uuid.UUID) uuid.UUID {
	t.Helper()
	identificador := uuid.NewV7()
	if _, erro := ambiente.banco.ExecContext(context.Background(), `INSERT INTO videos.videos
		(id, id_usuario, nome_usuario, email_usuario, nome_arquivo, tamanho_bytes, chave_objeto_video, status, recebido_em, atualizado_em)
		SELECT $1, id_usuario, nome_usuario, email_usuario, nome_arquivo, tamanho_bytes, $3, 'RECEBIDO', now(), now()
		FROM videos.videos WHERE id = $2`, identificador.String(), modelo.String(), montarChaveOriginal(identificador)); erro != nil {
		t.Fatalf("registrar o video fora da fila: %v", erro)
	}
	return identificador
}

// aguardarEventoPublicado confirma, pela outbox, que o broker aceitou o evento do video (RF05).
func (ambiente ambientePontaAPonta) aguardarEventoPublicado(t *testing.T, chaveRoteamento string, identificadorVideo uuid.UUID) {
	t.Helper()
	aguardar(t, func() bool {
		var publicado bool
		erro := ambiente.banco.QueryRowContext(context.Background(), `SELECT EXISTS (
			SELECT 1 FROM videos.outbox
			WHERE chave_roteamento = $1 AND conteudo->'dados'->>'idVideo' = $2 AND publicado_em IS NOT NULL)`,
			chaveRoteamento, identificadorVideo.String()).Scan(&publicado)
		if erro != nil {
			t.Fatalf("consultar a outbox: %v", erro)
		}
		return publicado
	}, func() string { return "o evento " + chaveRoteamento + " nao foi publicado a tempo" })
}

func (ambiente ambientePontaAPonta) publicarEvento(t *testing.T, exchange string, tipo string, dadosEvento any) {
	t.Helper()
	identificadorEvento := uuid.NewV7()
	corpo, erro := eventos.Codificar(identificadorEvento, tipo, time.Now(), dadosEvento)
	if erro != nil {
		t.Fatalf("codificar %s: %v", tipo, erro)
	}
	publicador, erro := ambiente.conexao.NovoPublicador(context.Background(), exchange)
	if erro != nil {
		t.Fatalf("criar publicador: %v", erro)
	}
	defer func() {
		if erro := publicador.Fechar(context.Background()); erro != nil {
			t.Errorf("fechar publicador: %v", erro)
		}
	}()
	if erro := publicador.Publicar(context.Background(), mensageria.Mensagem{Identificador: identificadorEvento.String(), ChaveRoteamento: tipo, Corpo: corpo}); erro != nil {
		t.Fatalf("publicar %s: %v", tipo, erro)
	}
}

func aguardar(t *testing.T, condicao func() bool, descreverFalha func() string) {
	t.Helper()
	aguardarPor(t, tempoMaximoEspera, condicao, descreverFalha)
}

func aguardarPor(t *testing.T, tempoMaximo time.Duration, condicao func() bool, descreverFalha func() string) {
	t.Helper()
	limite := time.Now().Add(tempoMaximo)
	for !condicao() {
		if time.Now().After(limite) {
			t.Fatal(descreverFalha())
		}
		time.Sleep(intervaloVerificacao)
	}
}

func converterParaJson(valor any) []byte {
	conteudo, erro := json.Marshal(valor)
	if erro != nil {
		return []byte(erro.Error())
	}
	return conteudo
}
