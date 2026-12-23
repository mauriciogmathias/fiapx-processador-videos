package pontaaponta

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
)

const variavelUrlJaeger = "URL_JAEGER_TESTES"

// etapasRastroVideo sao as do caminho de um video que deu certo, com o servico que faz cada uma.
var etapasRastroVideo = []string{
	"videos: POST /api/videos",
	"videos: gravar o video no armazenamento",
	"videos: publicar video.enviado",
	"processador: consumir processador.videos-enviados",
	"processador: analisar o video com o ffprobe",
	"processador: extrair os frames com o ffmpeg",
	"processador: gerar o zip",
	"processador: gravar no armazenamento",
	"processador: publicar video.processado",
	"videos: consumir videos.eventos-status",
	"videos: publicar notificacao.solicitada",
	"notificacao: consumir notificacao.pedidos",
	"notificacao: enviar o e-mail pelo SMTP",
}

// etapasComVideo precisam do atributo idVideo: e por ele que se acha o rastro de um video no Jaeger.
var etapasComVideo = []string{
	"videos: POST /api/videos",
	"processador: consumir processador.videos-enviados",
	"videos: consumir videos.eventos-status",
}

// etapaRastro e um trecho com o servico que o gravou, como "videos: POST /api/videos".
type etapaRastro struct {
	nome               string
	identificadorVideo string
}

// rastroJaeger traz so o necessario da resposta de /api/v3/traces, no formato do OpenTelemetry.
type rastroJaeger struct {
	Resultado struct {
		Recursos []struct {
			Recurso struct {
				Atributos []atributoRastro `json:"attributes"`
			} `json:"resource"`
			Escopos []struct {
				Trechos []struct {
					Nome      string           `json:"name"`
					Atributos []atributoRastro `json:"attributes"`
				} `json:"spans"`
			} `json:"scopeSpans"`
		} `json:"resourceSpans"`
	} `json:"result"`
}

type atributoRastro struct {
	Chave string `json:"key"`
	Valor struct {
		Texto string `json:"stringValue"`
	} `json:"value"`
}

func TestRastreamentoPontaAPonta(t *testing.T) {
	ambiente := prepararAmbiente(t)
	urlJaeger := os.Getenv(variavelUrlJaeger)
	if urlJaeger == "" {
		t.Skipf("defina %s para rodar o teste do rastreamento", variavelUrlJaeger)
	}

	t.Run("deve mostrar num rastro so o caminho do video, do envio ao e-mail, sem dados pessoais (RL21)", func(t *testing.T) {
		token := ambiente.entrarComUsuarioNovo(t)
		video := ambiente.enviarVideoAceito(t, token, "nome pessoal do video.mp4", videoTresSegundos)
		ambiente.aguardarStatus(t, token, video.Identificador, "CONCLUIDO")
		urlRastro := urlJaeger + "/api/v3/traces/" + ambiente.lerIdentificadorRastro(t, video.Identificador)

		var etapas []etapaRastro
		var etapasFaltando []string
		var corpoRastro string
		aguardar(t, func() bool {
			etapas, corpoRastro = ambiente.lerEtapasRastro(t, urlRastro)
			etapasFaltando = slices.DeleteFunc(slices.Clone(etapasRastroVideo), func(etapa string) bool { return contemEtapa(etapas, etapa) })
			return len(etapasFaltando) == 0
		}, func() string { return fmt.Sprintf("faltam etapas no rastro: %q", etapasFaltando) })

		for _, etapa := range etapas {
			if slices.Contains(etapasComVideo, etapa.nome) && etapa.identificadorVideo != video.Identificador.String() {
				t.Errorf("%s: idVideo inesperado: %q", etapa.nome, etapa.identificadorVideo)
			}
		}
		for _, textoProibido := range []string{"nome pessoal", "teste.", "exemplo.com", token} {
			if strings.Contains(corpoRastro, textoProibido) {
				t.Errorf("o rastro tem %q", textoProibido)
			}
		}
	})
}

func contemEtapa(etapas []etapaRastro, nome string) bool {
	return slices.ContainsFunc(etapas, func(etapa etapaRastro) bool { return etapa.nome == nome })
}

// lerIdentificadorRastro usa o contexto guardado na outbox: o segundo campo do traceparent.
func (ambiente ambientePontaAPonta) lerIdentificadorRastro(t *testing.T, identificadorVideo uuid.UUID) string {
	t.Helper()
	var contextoRastro string
	if erro := ambiente.banco.QueryRowContext(context.Background(), `SELECT contexto_rastro FROM videos.outbox
		WHERE chave_roteamento = $1 AND conteudo->'dados'->>'idVideo' = $2`,
		eventos.TipoVideoEnviado, identificadorVideo.String()).Scan(&contextoRastro); erro != nil {
		t.Fatalf("ler o contexto do rastro na outbox: %v", erro)
	}
	partes := strings.Split(contextoRastro, "-")
	if len(partes) != 4 {
		t.Fatalf("contexto do rastro inesperado: %q", contextoRastro)
	}
	return partes[1]
}

// lerEtapasRastro nao devolve nenhuma etapa enquanto o rastro nao chega, o que leva ate 5 s.
func (ambiente ambientePontaAPonta) lerEtapasRastro(t *testing.T, urlRastro string) ([]etapaRastro, string) {
	t.Helper()
	requisicao, erro := http.NewRequest(http.MethodGet, urlRastro, nil)
	if erro != nil {
		t.Fatalf("montar requisicao: %v", erro)
	}
	resposta := ambiente.enviarRequisicao(t, requisicao)
	if resposta.codigoStatus == http.StatusNotFound {
		return nil, ""
	}
	var rastro rastroJaeger
	if erro := json.Unmarshal(resposta.corpo, &rastro); erro != nil {
		t.Fatalf("ler o rastro: %v: %s", erro, resposta.corpo)
	}
	var etapas []etapaRastro
	for _, recurso := range rastro.Resultado.Recursos {
		for _, escopo := range recurso.Escopos {
			for _, trecho := range escopo.Trechos {
				etapas = append(etapas, etapaRastro{
					nome:               lerAtributo(recurso.Recurso.Atributos, "service.name") + ": " + trecho.Nome,
					identificadorVideo: lerAtributo(trecho.Atributos, "idVideo"),
				})
			}
		}
	}
	return etapas, string(resposta.corpo)
}

func lerAtributo(atributos []atributoRastro, chave string) string {
	for _, atributo := range atributos {
		if atributo.Chave == chave {
			return atributo.Valor.Texto
		}
	}
	return ""
}
