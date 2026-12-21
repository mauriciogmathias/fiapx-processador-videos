package pontaaponta

import (
	"net/http"
	"strings"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/mensageria"
)

const quantidadeFramesTeste = 245

func TestEnvioEStatusPontaAPonta(t *testing.T) {
	ambiente := prepararAmbiente(t)
	token := ambiente.entrarComUsuarioNovo(t)

	t.Run("deve aceitar o video, listar como RECEBIDO e publicar o pedido de processamento", func(t *testing.T) {
		video := ambiente.enviarVideoAceito(t, token, "aula 01.mp4")
		if video.Status != "RECEBIDO" || video.NomeArquivo != "aula 01.mp4" || video.TamanhoBytes != int64(len(cabecalhoMp4)) {
			t.Fatalf("video inesperado: %+v", video)
		}
		ambiente.aguardarVideo(t, token, video.Identificador, func(listado videoResposta) bool { return listado.Status == "RECEBIDO" })
		ambiente.aguardarEventoPublicado(t, eventos.TipoVideoEnviado, video.Identificador)
	})

	t.Run("deve passar por PROCESSANDO e chegar a CONCLUIDO com os frames e o prazo de retencao", func(t *testing.T) {
		video := ambiente.enviarVideoAceito(t, token, "aula 02.mp4")
		ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoVideoProcessando, eventos.VideoProcessando{IdentificadorVideo: video.Identificador, Tentativa: 1})
		ambiente.aguardarVideo(t, token, video.Identificador, func(listado videoResposta) bool { return listado.Status == "PROCESSANDO" })

		ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoVideoProcessado, eventos.VideoProcessado{
			IdentificadorVideo: video.Identificador, ChaveObjetoZip: "zips/" + video.Identificador.String() + ".zip",
			QuantidadeFrames: quantidadeFramesTeste, TamanhoZipBytes: 1024, Tentativa: 1,
		})
		concluido := ambiente.aguardarVideo(t, token, video.Identificador, func(listado videoResposta) bool { return listado.Status == "CONCLUIDO" })
		if concluido.QuantidadeFrames == nil || *concluido.QuantidadeFrames != quantidadeFramesTeste || concluido.DisponivelAte == nil || concluido.MensagemErro != nil {
			t.Fatalf("video concluido inesperado: %+v", concluido)
		}
	})

	t.Run("deve ignorar um evento atrasado depois do status final", func(t *testing.T) {
		video := ambiente.enviarVideoAceito(t, token, "aula 03.mp4")
		ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoVideoFalhou, eventos.VideoFalhou{
			IdentificadorVideo: video.Identificador, CodigoMotivo: eventos.MotivoDuracaoExcedida, Tentativa: 1,
		})
		comErro := ambiente.aguardarVideo(t, token, video.Identificador, func(listado videoResposta) bool { return listado.Status == "ERRO" })
		if comErro.MensagemErro == nil || *comErro.MensagemErro == "" || comErro.DisponivelAte == nil {
			t.Fatalf("video com erro inesperado: %+v", comErro)
		}
		ambiente.aguardarEventoPublicado(t, eventos.TipoNotificacaoSolicitada, video.Identificador)

		ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoVideoProcessando, eventos.VideoProcessando{IdentificadorVideo: video.Identificador, Tentativa: 2})
		marcador := ambiente.enviarVideoAceito(t, token, "marcador.mp4")
		ambiente.publicarEvento(t, mensageria.ExchangeEventos, eventos.TipoVideoProcessando, eventos.VideoProcessando{IdentificadorVideo: marcador.Identificador, Tentativa: 1})
		// A fila entrega em ordem: quando o marcador muda, o evento atrasado ja foi tratado.
		ambiente.aguardarVideo(t, token, marcador.Identificador, func(listado videoResposta) bool { return listado.Status == "PROCESSANDO" })
		ambiente.aguardarVideo(t, token, video.Identificador, func(listado videoResposta) bool { return listado.Status == "ERRO" })
	})

	t.Run("deve marcar ERRO quando o pedido de processamento chega as mensagens mortas", func(t *testing.T) {
		video := ambiente.enviarVideoAceito(t, token, "aula 04.mp4")
		ambiente.publicarEvento(t, exchangeMensagensMortas, eventos.TipoVideoEnviado, eventos.VideoEnviado{
			IdentificadorVideo: video.Identificador, ChaveObjetoVideo: "videos/" + video.Identificador.String() + ".mp4",
		})
		comErro := ambiente.aguardarVideo(t, token, video.Identificador, func(listado videoResposta) bool { return listado.Status == "ERRO" })
		if comErro.MensagemErro == nil || *comErro.MensagemErro == "" {
			t.Fatalf("video com erro inesperado: %+v", comErro)
		}
		ambiente.aguardarEventoPublicado(t, eventos.TipoNotificacaoSolicitada, video.Identificador)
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
		verificarErro(t, ambiente.enviarVideo(t, "", "aula.mp4", cabecalhoMp4), http.StatusUnauthorized, "TOKEN_INVALIDO")
	})

	t.Run("deve recusar com 415 um texto renomeado para .mp4", func(t *testing.T) {
		verificarErro(t, ambiente.enviarVideo(t, token, "falso.mp4", []byte("isto nao e um video, e so um texto qualquer")), http.StatusUnsupportedMediaType, "FORMATO_NAO_ACEITO")
	})

	t.Run("deve recusar com 415 uma extensao fora da lista", func(t *testing.T) {
		verificarErro(t, ambiente.enviarVideo(t, token, "planilha.xlsx", cabecalhoMp4), http.StatusUnsupportedMediaType, "FORMATO_NAO_ACEITO")
	})

	t.Run("nao deve registrar nenhum video recusado", func(t *testing.T) {
		if videos := ambiente.listarVideos(t, token); len(videos) != 0 {
			t.Fatalf("esperava nenhum video, recebeu %d", len(videos))
		}
	})
}
