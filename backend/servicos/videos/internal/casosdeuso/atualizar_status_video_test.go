package casosdeuso

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const prazoRetencaoTeste = 7 * 24 * time.Hour

type cenarioStatus struct {
	repositorio   *repositorioVideosEmMemoria
	armazenamento *armazenamentoEmMemoria
	atualizar     *AtualizarStatusVideo
	video         dominio.Video
}

func novoCenarioStatus() cenarioStatus {
	repositorio := novoRepositorioVideosEmMemoria()
	armazenamento := novoArmazenamentoEmMemoria()
	video := dominio.NovoVideoRecebido(uuid.NewV7(), donoEnvio, "aula-01.mp4", 1024, "videos/x.mp4", momentoFixo)
	repositorio.videos[video.Identificador] = video
	armazenamento.objetos[video.ChaveObjetoVideo] = []byte("video original")
	return cenarioStatus{
		repositorio:   repositorio,
		armazenamento: armazenamento,
		atualizar:     NovoAtualizarStatusVideo(repositorio, armazenamento, prazoRetencaoTeste, obterMomentoFixo),
		video:         video,
	}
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

	t.Run("deve concluir com o zip e os frames e pedir um unico aviso, mesmo com o evento repetido (RL19)", func(t *testing.T) {
		cenario := novoCenarioStatus()
		for range 2 {
			if erro := cenario.atualizar.MarcarConcluido(contexto, cenario.video.Identificador, "zips/x.zip", 245); erro != nil {
				t.Fatalf("marcar concluido: %v", erro)
			}
		}
		video := cenario.videoGravado()
		if video.Status != dominio.StatusConcluido || video.QuantidadeFrames != 245 || video.FinalizadoEm != momentoFixo || len(cenario.repositorio.eventosGravados) != 1 {
			t.Fatalf("eventos=%d video inesperado: %+v", len(cenario.repositorio.eventosGravados), video)
		}
		verificarPedidoNotificacao(t, cenario.repositorio.eventosGravados[0], cenario.video, eventos.NotificacaoSolicitada{
			Status: string(dominio.StatusConcluido), QuantidadeFrames: 245, DisponivelAte: momentoFixo.Add(prazoRetencaoTeste),
		})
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
		verificarPedidoNotificacao(t, cenario.repositorio.eventosGravados[0], cenario.video, eventos.NotificacaoSolicitada{
			Status: string(dominio.StatusErro), Mensagem: dominio.MotivoVideoIlegivel.Mensagem(),
		})
	})

	t.Run("nao deve pedir notificacao para uma falha que chega depois da conclusao", func(t *testing.T) {
		cenario := novoCenarioStatus()
		if erro := cenario.atualizar.MarcarConcluido(contexto, cenario.video.Identificador, "zips/x.zip", 245); erro != nil {
			t.Fatalf("marcar concluido: %v", erro)
		}
		if erro := cenario.atualizar.MarcarErro(contexto, cenario.video.Identificador, dominio.MotivoFalhaProcessamento); erro != nil {
			t.Fatalf("marcar erro: %v", erro)
		}
		if cenario.videoGravado().Status != dominio.StatusConcluido || len(cenario.repositorio.eventosGravados) != 1 {
			t.Fatal("a falha atrasada nao podia mudar o video nem pedir outra notificacao")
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

func verificarPedidoNotificacao(t *testing.T, evento EventoSaida, video dominio.Video, esperado eventos.NotificacaoSolicitada) {
	t.Helper()
	envelope, erro := eventos.Decodificar(evento.Conteudo)
	if erro != nil {
		t.Fatalf("decodificar evento: %v", erro)
	}
	var pedido eventos.NotificacaoSolicitada
	if erro := envelope.LerDados(&pedido); erro != nil {
		t.Fatalf("ler dados: %v", erro)
	}
	esperado.IdentificadorVideo, esperado.NomeArquivo = video.Identificador, video.NomeArquivo
	esperado.Email, esperado.NomeUsuario = video.Dono.Email, video.Dono.NomeUsuario
	if evento.ChaveRoteamento != eventos.TipoNotificacaoSolicitada || pedido != esperado {
		t.Fatalf("pedido de notificacao inesperado: %+v", pedido)
	}
}

func TestApagarOriginalNaConclusao(t *testing.T) {
	contexto := context.Background()
	concluir := func(cenario cenarioStatus) error {
		return cenario.atualizar.MarcarConcluido(contexto, cenario.video.Identificador, "zips/x.zip", 245)
	}

	t.Run("deve apagar o original e registrar a exclusao ao confirmar a conclusao", func(t *testing.T) {
		cenario := novoCenarioStatus()
		if erro := concluir(cenario); erro != nil {
			t.Fatalf("concluir: %v", erro)
		}
		if _, existe := cenario.armazenamento.objetos[cenario.video.ChaveObjetoVideo]; existe || !cenario.videoGravado().VideoOriginalApagadoEm.Equal(momentoFixo) {
			t.Fatalf("o original devia ter sido apagado e registrado: %+v", cenario.videoGravado())
		}
	})

	t.Run("nao deve tocar no armazenamento quando a conclusao chega repetida", func(t *testing.T) {
		cenario := novoCenarioStatus()
		for range 2 {
			if erro := concluir(cenario); erro != nil {
				t.Fatalf("concluir: %v", erro)
			}
		}
		if len(cenario.armazenamento.chavesApagadas) != 1 {
			t.Fatalf("esperava uma unica exclusao, recebeu %v", cenario.armazenamento.chavesApagadas)
		}
	})

	t.Run("deve manter a conclusao e adiar a exclusao quando o armazenamento falha", func(t *testing.T) {
		cenario := novoCenarioStatus()
		cenario.armazenamento.erroRemocao = errors.New("armazenamento fora do ar")
		if erro := concluir(cenario); !errors.Is(erro, ErroApagarOriginalAdiado) {
			t.Fatalf("esperava ErroApagarOriginalAdiado, recebeu %v", erro)
		}
		if gravado := cenario.videoGravado(); gravado.Status != dominio.StatusConcluido || !originalPendente(gravado) {
			t.Fatalf("o video devia estar concluido com o original pendente: %+v", gravado)
		}
	})

	t.Run("deve adiar quando o registro da exclusao falha", func(t *testing.T) {
		cenario := novoCenarioStatus()
		cenario.repositorio.erroAlteracao, cenario.repositorio.alteracoesAntesDoErro = errors.New("banco fora do ar"), 1
		if erro := concluir(cenario); !errors.Is(erro, ErroApagarOriginalAdiado) {
			t.Fatalf("esperava ErroApagarOriginalAdiado, recebeu %v", erro)
		}
		if cenario.videoGravado().Status != dominio.StatusConcluido {
			t.Fatal("a conclusao devia estar gravada")
		}
	})

	t.Run("nao deve apagar nada quando a conclusao nao e gravada", func(t *testing.T) {
		cenario := novoCenarioStatus()
		cenario.repositorio.erroAlteracao = errors.New("banco fora do ar")
		if erro := concluir(cenario); erro == nil || errors.Is(erro, ErroApagarOriginalAdiado) {
			t.Fatalf("esperava so a falha do banco, recebeu %v", erro)
		}
		if len(cenario.armazenamento.chavesApagadas) != 0 {
			t.Fatal("o original nao devia ser apagado")
		}
	})
}
