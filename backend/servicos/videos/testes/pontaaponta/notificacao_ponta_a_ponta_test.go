package pontaaponta

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
)

type emailRecebido struct {
	Identificador string `json:"ID"`
	Destinatarios []struct {
		Endereco string `json:"Address"`
	} `json:"To"`
	Assunto string `json:"Subject"`
	Texto   string `json:"Text"`
}

func TestNotificacaoPontaAPonta(t *testing.T) {
	ambiente := prepararAmbiente(t)
	token := ambiente.entrarComUsuarioNovo(t)

	t.Run("deve avisar por e-mail o dono do video que terminou em ERRO, com o motivo (RF08, RL10)", func(t *testing.T) {
		video := ambiente.enviarVideoAceito(t, token, "aula com acentuação.mp4", videoIlegivel)
		email := ambiente.lerEmail(t, ambiente.aguardarEmail(t, video.Identificador))
		if len(email.Destinatarios) != 1 || email.Destinatarios[0].Endereco != ambiente.buscarEmailDono(t, video.Identificador) {
			t.Fatalf("destinatarios inesperados: %+v", email.Destinatarios)
		}
		if email.Assunto != "Não foi possível processar o seu vídeo" || !strings.Contains(email.Texto, video.NomeArquivo) || !strings.Contains(email.Texto, mensagemVideoIlegivel) {
			t.Fatalf("e-mail inesperado: %+v", email)
		}
	})

	t.Run("deve enviar um so e-mail quando o pedido chega repetido", func(t *testing.T) {
		repetido, marcador := uuid.NewV7(), uuid.NewV7()
		for _, identificador := range []uuid.UUID{repetido, repetido, marcador} {
			ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoNotificacaoSolicitada, eventos.NotificacaoSolicitada{
				IdentificadorVideo: identificador, Email: "repetido@exemplo.com", NomeUsuario: "repetido", NomeArquivo: "aula.mp4", Status: "ERRO", Mensagem: mensagemVideoIlegivel,
			})
		}
		// A fila entrega em ordem: quando o e-mail do marcador chega, os dois pedidos ja foram tratados.
		ambiente.aguardarEmail(t, marcador)
		if emails := ambiente.buscarEmails(t, repetido); len(emails) != 1 {
			t.Fatalf("esperava 1 e-mail, recebeu %d", len(emails))
		}
	})

	t.Run("deve avisar por e-mail que o video ficou pronto, uma unica vez mesmo com o evento repetido (RL19)", func(t *testing.T) {
		video := ambiente.enviarVideoAceito(t, token, "aula boa.mp4", videoTresSegundos)
		email := ambiente.lerEmail(t, ambiente.aguardarEmail(t, video.Identificador))
		if len(email.Destinatarios) != 1 || email.Destinatarios[0].Endereco != ambiente.buscarEmailDono(t, video.Identificador) {
			t.Fatalf("destinatarios inesperados: %+v", email.Destinatarios)
		}
		if email.Assunto != "As imagens do seu vídeo estão prontas" || !strings.Contains(email.Texto, video.NomeArquivo) || !strings.Contains(email.Texto, "Imagens extraídas: 3") || !strings.Contains(email.Texto, "/#/videos") {
			t.Fatalf("e-mail inesperado: %+v", email)
		}
		ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoVideoProcessado, eventos.VideoProcessado{
			IdentificadorVideo: video.Identificador, ChaveObjetoZip: "zips/" + video.Identificador.String() + ".zip", QuantidadeFrames: quantidadeFramesTeste, Tentativa: 2,
		})
		// A fila entrega em ordem: quando o e-mail do marcador chega, o evento repetido ja foi tratado.
		marcador := ambiente.enviarVideoAceito(t, token, "aula ruim.mp4", videoIlegivel)
		ambiente.aguardarEmail(t, marcador.Identificador)
		if pedidos, emails := ambiente.contarPedidosNotificacao(t, video.Identificador), ambiente.buscarEmails(t, video.Identificador); pedidos != 1 || len(emails) != 1 {
			t.Fatalf("esperava 1 pedido e 1 e-mail, recebeu %d e %d", pedidos, len(emails))
		}
	})
}

// buscarEmails usa o Message-ID, que leva o identificador do video.
func (ambiente ambientePontaAPonta) buscarEmails(t *testing.T, identificadorVideo uuid.UUID) []emailRecebido {
	t.Helper()
	var resultado struct {
		Emails []emailRecebido `json:"messages"`
	}
	ambiente.consultarMailpit(t, "/api/v1/search?query="+url.QueryEscape("message-id:"+identificadorVideo.String()), &resultado)
	return resultado.Emails
}

func (ambiente ambientePontaAPonta) aguardarEmail(t *testing.T, identificadorVideo uuid.UUID) emailRecebido {
	t.Helper()
	var emails []emailRecebido
	aguardar(t, func() bool {
		emails = ambiente.buscarEmails(t, identificadorVideo)
		return len(emails) > 0
	}, func() string { return "o e-mail do video " + identificadorVideo.String() + " nao chegou a tempo" })
	return emails[0]
}

// lerEmail busca o texto, que a pesquisa do Mailpit nao devolve.
func (ambiente ambientePontaAPonta) lerEmail(t *testing.T, resumo emailRecebido) emailRecebido {
	t.Helper()
	var email emailRecebido
	ambiente.consultarMailpit(t, "/api/v1/message/"+url.PathEscape(resumo.Identificador), &email)
	return email
}

func (ambiente ambientePontaAPonta) consultarMailpit(t *testing.T, caminho string, destino any) {
	t.Helper()
	requisicao, erro := http.NewRequest(http.MethodGet, ambiente.urlMailpit+caminho, nil)
	if erro != nil {
		t.Fatalf("montar requisicao: %v", erro)
	}
	resposta := ambiente.enviarRequisicao(t, requisicao)
	if resposta.codigoStatus != http.StatusOK {
		t.Fatalf("consultar o Mailpit: %d %s", resposta.codigoStatus, resposta.corpo)
	}
	if erro := json.Unmarshal(resposta.corpo, destino); erro != nil {
		t.Fatalf("ler a resposta do Mailpit: %v", erro)
	}
}

func (ambiente ambientePontaAPonta) contarPedidosNotificacao(t *testing.T, identificadorVideo uuid.UUID) int {
	t.Helper()
	var quantidade int
	if erro := ambiente.banco.QueryRowContext(context.Background(), "SELECT count(*) FROM videos.outbox WHERE chave_roteamento = $1 AND conteudo->'dados'->>'idVideo' = $2",
		eventos.TipoNotificacaoSolicitada, identificadorVideo.String()).Scan(&quantidade); erro != nil {
		t.Fatalf("contar os pedidos de notificacao: %v", erro)
	}
	return quantidade
}

func (ambiente ambientePontaAPonta) buscarEmailDono(t *testing.T, identificadorVideo uuid.UUID) string {
	t.Helper()
	var email string
	if erro := ambiente.banco.QueryRowContext(context.Background(), "SELECT email_usuario FROM videos.videos WHERE id = $1", identificadorVideo.String()).Scan(&email); erro != nil {
		t.Fatalf("buscar o e-mail do dono: %v", erro)
	}
	return email
}
