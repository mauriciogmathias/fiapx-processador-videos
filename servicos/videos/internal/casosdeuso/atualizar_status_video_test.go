package casosdeuso

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/dominio"
)

type cenarioStatus struct {
	repositorio *repositorioVideosEmMemoria
	atualizar   *AtualizarStatusVideo
	video       dominio.Video
}

func novoCenarioStatus() cenarioStatus {
	repositorio := novoRepositorioVideosEmMemoria()
	video := dominio.NovoVideoRecebido(uuid.NewV7(), donoEnvio, "aula-01.mp4", 1024, "videos/x.mp4", momentoFixo)
	repositorio.videos[video.Identificador] = video
	return cenarioStatus{repositorio: repositorio, atualizar: NovoAtualizarStatusVideo(repositorio, obterMomentoFixo), video: video}
}

func (cenario cenarioStatus) videoGravado() dominio.Video {
	return cenario.repositorio.videos[cenario.video.Identificador]
}

func TestAtualizarStatusVideo(t *testing.T) {
	contexto := context.Background()

	t.Run("deve marcar PROCESSANDO e ignorar o evento repetido sem gravar de novo", func(t *testing.T) {
		cenario := novoCenarioStatus()
		for range 2 {
			if erro := cenario.atualizar.MarcarProcessando(contexto, cenario.video.Identificador); erro != nil {
				t.Fatalf("marcar processando: %v", erro)
			}
		}
		if cenario.videoGravado().Status != dominio.StatusProcessando || cenario.repositorio.quantidadeGravacoes != 1 {
			t.Fatalf("status=%s gravacoes=%d", cenario.videoGravado().Status, cenario.repositorio.quantidadeGravacoes)
		}
	})

	t.Run("deve concluir com o zip e os frames, sem gerar eventos", func(t *testing.T) {
		cenario := novoCenarioStatus()
		if erro := cenario.atualizar.MarcarConcluido(contexto, cenario.video.Identificador, "zips/x.zip", 245); erro != nil {
			t.Fatalf("marcar concluido: %v", erro)
		}
		video := cenario.videoGravado()
		if video.Status != dominio.StatusConcluido || video.QuantidadeFrames != 245 || video.FinalizadoEm != momentoFixo || len(cenario.repositorio.eventosGravados) != 0 {
			t.Fatalf("video inesperado: %+v", video)
		}
	})

	t.Run("deve recusar a conclusao sem zip", func(t *testing.T) {
		cenario := novoCenarioStatus()
		if erro := cenario.atualizar.MarcarConcluido(contexto, cenario.video.Identificador, "", 245); !errors.Is(erro, dominio.ErroResultadoInvalido) {
			t.Fatalf("esperava ErroResultadoInvalido, recebeu %v", erro)
		}
	})

	t.Run("deve marcar ERRO e pedir uma unica notificacao, mesmo com a falha repetida", func(t *testing.T) {
		cenario := novoCenarioStatus()
		for range 2 {
			if erro := cenario.atualizar.MarcarErro(contexto, cenario.video.Identificador, dominio.MotivoVideoIlegivel); erro != nil {
				t.Fatalf("marcar erro: %v", erro)
			}
		}
		if cenario.videoGravado().Status != dominio.StatusErro || len(cenario.repositorio.eventosGravados) != 1 {
			t.Fatalf("status=%s eventos=%d", cenario.videoGravado().Status, len(cenario.repositorio.eventosGravados))
		}
		verificarPedidoNotificacao(t, cenario.repositorio.eventosGravados[0], cenario.video)
	})

	t.Run("nao deve pedir notificacao para uma falha que chega depois da conclusao", func(t *testing.T) {
		cenario := novoCenarioStatus()
		if erro := cenario.atualizar.MarcarConcluido(contexto, cenario.video.Identificador, "zips/x.zip", 245); erro != nil {
			t.Fatalf("marcar concluido: %v", erro)
		}
		if erro := cenario.atualizar.MarcarErro(contexto, cenario.video.Identificador, dominio.MotivoFalhaProcessamento); erro != nil {
			t.Fatalf("marcar erro: %v", erro)
		}
		if cenario.videoGravado().Status != dominio.StatusConcluido || len(cenario.repositorio.eventosGravados) != 0 {
			t.Fatal("a falha atrasada nao podia mudar o video nem pedir notificacao")
		}
	})

	t.Run("deve recusar motivo desconhecido sem gravar nada", func(t *testing.T) {
		cenario := novoCenarioStatus()
		erro := cenario.atualizar.MarcarErro(contexto, cenario.video.Identificador, "SAIDA_DO_FFMPEG")
		if !errors.Is(erro, dominio.ErroMotivoDesconhecido) || cenario.repositorio.quantidadeGravacoes != 0 {
			t.Fatalf("esperava ErroMotivoDesconhecido, recebeu %v", erro)
		}
	})

	t.Run("deve informar video inexistente", func(t *testing.T) {
		cenario := novoCenarioStatus()
		if erro := cenario.atualizar.MarcarProcessando(contexto, uuid.NewV7()); !errors.Is(erro, dominio.ErroVideoNaoEncontrado) {
			t.Fatalf("esperava ErroVideoNaoEncontrado, recebeu %v", erro)
		}
	})
}

func verificarPedidoNotificacao(t *testing.T, evento EventoSaida, video dominio.Video) {
	t.Helper()
	envelope, erro := eventos.Decodificar(evento.Conteudo)
	if erro != nil {
		t.Fatalf("decodificar evento: %v", erro)
	}
	var pedido eventos.NotificacaoSolicitada
	if erro := envelope.LerDados(&pedido); erro != nil {
		t.Fatalf("ler dados: %v", erro)
	}
	esperado := eventos.NotificacaoSolicitada{
		IdentificadorVideo: video.Identificador,
		Email:              video.Dono.Email,
		NomeUsuario:        video.Dono.NomeUsuario,
		NomeArquivo:        video.NomeArquivo,
		Mensagem:           dominio.MotivoVideoIlegivel.Mensagem(),
	}
	if evento.ChaveRoteamento != eventos.TipoNotificacaoSolicitada || pedido != esperado {
		t.Fatalf("pedido de notificacao inesperado: %+v", pedido)
	}
}
