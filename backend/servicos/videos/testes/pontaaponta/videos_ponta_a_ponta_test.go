package pontaaponta

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
)

const (
	quantidadeFramesTeste = 3
	// Prova que o motivo veio do video.falhou, e nao da mensagem generica das mensagens mortas.
	mensagemVideoIlegivel = "O arquivo enviado não pôde ser lido como vídeo."
)

func TestEnvioEStatusPontaAPonta(t *testing.T) {
	ambiente := prepararAmbiente(t)
	token := ambiente.entrarComUsuarioNovo(t)

	t.Run("deve responder RECEBIDO na hora, processar e chegar a CONCLUIDO com 1 frame por segundo (RF02, RL05, RL07)", func(t *testing.T) {
		video := ambiente.enviarVideoAceito(t, token, "aula 01.mp4", videoTresSegundos)
		if video.Status != "RECEBIDO" || video.NomeArquivo != "aula 01.mp4" || video.TamanhoBytes != int64(len(videoTresSegundos)) {
			t.Fatalf("video inesperado: %+v", video)
		}
		ambiente.aguardarEventoPublicado(t, eventos.TipoVideoEnviado, video.Identificador)
		concluido := ambiente.aguardarStatus(t, token, video.Identificador, "CONCLUIDO")
		if concluido.QuantidadeFrames == nil || *concluido.QuantidadeFrames != quantidadeFramesTeste || concluido.DisponivelAte == nil || concluido.MensagemErro != nil {
			t.Fatalf("video concluido inesperado: %+v", concluido)
		}
	})

	t.Run("deve concluir todos os videos enviados de uma vez (RF04, RL04)", func(t *testing.T) {
		var enviados []videoResposta
		for _, nomeArquivo := range []string{"lote 1.mp4", "lote 2.mp4", "lote 3.mp4"} {
			enviados = append(enviados, ambiente.enviarVideoAceito(t, token, nomeArquivo, videoTresSegundos))
		}
		for _, enviado := range enviados {
			ambiente.aguardarStatus(t, token, enviado.Identificador, "CONCLUIDO")
		}
	})

	t.Run("deve devolver o mesmo video quando o envio e repetido, sem criar outro (RF05)", func(t *testing.T) {
		tokenRepeticao, codigoEnvio := ambiente.entrarComUsuarioNovo(t), uuid.New()
		var identificadores []uuid.UUID
		for range 2 {
			requisicao, erro := ambiente.montarEnvio(tokenRepeticao, codigoEnvio, "aula repetida.mp4", videoTresSegundos)
			if erro != nil {
				t.Fatalf("montar o envio: %v", erro)
			}
			var video videoResposta
			resposta := ambiente.enviarRequisicao(t, requisicao)
			if resposta.codigoStatus != http.StatusAccepted || json.Unmarshal(resposta.corpo, &video) != nil {
				t.Fatalf("esperava 202 com o video, recebeu %d %s", resposta.codigoStatus, resposta.corpo)
			}
			identificadores = append(identificadores, video.Identificador)
		}
		ambiente.aguardarStatus(t, tokenRepeticao, identificadores[0], "CONCLUIDO")
		if videos := ambiente.listarVideos(t, tokenRepeticao); identificadores[0] != identificadores[1] || len(videos) != 1 {
			t.Fatalf("esperava um unico video, recebeu %v e %d na lista", identificadores, len(videos))
		}
	})

	ilegivel := ambiente.enviarVideoAceito(t, token, "aula ilegivel.mp4", videoIlegivel)

	t.Run("deve levar a ERRO, com mensagem amigavel e pedido de notificacao, o video que o ffprobe recusa (RF08, RL08)", func(t *testing.T) {
		comErro := ambiente.aguardarStatus(t, token, ilegivel.Identificador, "ERRO")
		if comErro.MensagemErro == nil || *comErro.MensagemErro != mensagemVideoIlegivel || comErro.DisponivelAte == nil {
			t.Fatalf("video com erro inesperado: %+v", comErro)
		}
		ambiente.aguardarEventoPublicado(t, eventos.TipoNotificacaoSolicitada, ilegivel.Identificador)
	})

	t.Run("deve ignorar um evento atrasado depois do status final (RL16)", func(t *testing.T) {
		ambiente.aguardarStatus(t, token, ilegivel.Identificador, "ERRO")
		ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoVideoProcessando, eventos.VideoProcessando{IdentificadorVideo: ilegivel.Identificador, Tentativa: 2})
		marcador := ambiente.registrarVideoForaDaFila(t, ilegivel.Identificador)
		ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoVideoProcessando, eventos.VideoProcessando{IdentificadorVideo: marcador, Tentativa: 1})
		// A fila entrega em ordem: quando o marcador muda, o evento atrasado ja foi tratado.
		ambiente.aguardarStatus(t, token, marcador, "PROCESSANDO")
		ambiente.aguardarStatus(t, token, ilegivel.Identificador, "ERRO")
	})

	t.Run("deve marcar ERRO quando o pedido de processamento chega as mensagens mortas (RF05)", func(t *testing.T) {
		identificador := ambiente.registrarVideoForaDaFila(t, ilegivel.Identificador)
		ambiente.publicarEvento(t, exchangeMensagensMortas, eventos.TipoVideoEnviado, eventos.VideoEnviado{
			IdentificadorVideo: identificador, ChaveObjetoVideo: montarChaveOriginal(identificador),
		})
		comErro := ambiente.aguardarStatus(t, token, identificador, "ERRO")
		if comErro.MensagemErro == nil || *comErro.MensagemErro == "" {
			t.Fatalf("video com erro inesperado: %+v", comErro)
		}
		ambiente.aguardarEventoPublicado(t, eventos.TipoNotificacaoSolicitada, identificador)
	})

	t.Run("deve levar a ERRO o pedido cujo video original nao existe no armazenamento (RF05)", func(t *testing.T) {
		identificador := ambiente.registrarVideoForaDaFila(t, ilegivel.Identificador)
		ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoVideoEnviado, eventos.VideoEnviado{
			IdentificadorVideo: identificador, ChaveObjetoVideo: montarChaveOriginal(identificador),
		})
		ambiente.aguardarStatus(t, token, identificador, "ERRO")
	})

	t.Run("nao deve mostrar os videos de um usuario a outro", func(t *testing.T) {
		if videosDoOutro := ambiente.listarVideos(t, ambiente.entrarComUsuarioNovo(t)); len(videosDoOutro) != 0 {
			t.Fatalf("o outro usuario viu %d videos", len(videosDoOutro))
		}
	})
}

func TestEnvioRecusadoPontaAPonta(t *testing.T) {
	ambiente := prepararAmbiente(t)
	token := ambiente.entrarComUsuarioNovo(t)

	verificarErro := func(t *testing.T, resposta respostaHttp, statusEsperado int, codigoEsperado string) {
		t.Helper()
		if resposta.codigoStatus != statusEsperado || !strings.Contains(string(resposta.corpo), `"codigo":"`+codigoEsperado+`"`) {
			t.Fatalf("esperava %d %s, recebeu %d %s", statusEsperado, codigoEsperado, resposta.codigoStatus, resposta.corpo)
		}
	}

	t.Run("deve recusar o envio sem token com 401", func(t *testing.T) {
		verificarErro(t, ambiente.enviarVideo(t, "", "aula.mp4", videoIlegivel), http.StatusUnauthorized, "TOKEN_INVALIDO")
	})

	t.Run("deve recusar com 415 um texto renomeado para .mp4", func(t *testing.T) {
		verificarErro(t, ambiente.enviarVideo(t, token, "falso.mp4", []byte("isto nao e um video, e so um texto qualquer")), http.StatusUnsupportedMediaType, "FORMATO_NAO_ACEITO")
	})

	t.Run("deve recusar com 415 uma extensao fora da lista", func(t *testing.T) {
		verificarErro(t, ambiente.enviarVideo(t, token, "planilha.xlsx", videoIlegivel), http.StatusUnsupportedMediaType, "FORMATO_NAO_ACEITO")
	})

	t.Run("nao deve registrar nenhum video recusado", func(t *testing.T) {
		if videos := ambiente.listarVideos(t, token); len(videos) != 0 {
			t.Fatalf("esperava nenhum video, recebeu %d", len(videos))
		}
	})
}
