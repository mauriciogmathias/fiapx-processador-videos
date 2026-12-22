package casosdeuso

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/dominio"
)

// ErroApagarOriginalAdiado indica que o video foi concluido, mas o original nao foi apagado: a
// conclusao vale, e a limpeza periodica apaga o original depois (RL15).
var ErroApagarOriginalAdiado = errors.New("a exclusao do video original ficou para a limpeza periodica")

// AtualizarStatusVideo aplica os eventos do processador a maquina de estados. Eventos
// repetidos ou atrasados nao gravam nada (ADR 0004).
type AtualizarStatusVideo struct {
	repositorio   RepositorioVideos
	armazenamento ArmazenamentoObjetos
	obterAgora    func() time.Time
}

func NovoAtualizarStatusVideo(repositorio RepositorioVideos, armazenamento ArmazenamentoObjetos, obterAgora func() time.Time) *AtualizarStatusVideo {
	return &AtualizarStatusVideo{repositorio: repositorio, armazenamento: armazenamento, obterAgora: obterAgora}
}

func (casoDeUso *AtualizarStatusVideo) MarcarProcessando(contexto context.Context, identificadorVideo uuid.UUID) error {
	agora := casoDeUso.obterAgora().UTC()
	return casoDeUso.repositorio.AlterarVideo(contexto, identificadorVideo, func(video *dominio.Video) (bool, []EventoSaida, error) {
		return video.MarcarProcessando(agora), nil, nil
	})
}

// MarcarConcluido apaga o video original logo depois de confirmar a conclusao, como o projeto
// base fazia (RL15). So a transicao confirmada apaga: um evento repetido nao toca no armazenamento.
func (casoDeUso *AtualizarStatusVideo) MarcarConcluido(contexto context.Context, identificadorVideo uuid.UUID, chaveObjetoZip string, quantidadeFrames int) error {
	agora := casoDeUso.obterAgora().UTC()
	var chaveObjetoVideo string
	erro := casoDeUso.repositorio.AlterarVideo(contexto, identificadorVideo, func(video *dominio.Video) (bool, []EventoSaida, error) {
		alterado, erro := video.MarcarConcluido(chaveObjetoZip, quantidadeFrames, agora)
		if alterado {
			chaveObjetoVideo = video.ChaveObjetoVideo
		}
		return alterado, nil, erro
	})
	if erro != nil || chaveObjetoVideo == "" {
		return erro
	}
	return casoDeUso.apagarVideoOriginal(contexto, identificadorVideo, chaveObjetoVideo, agora)
}

func (casoDeUso *AtualizarStatusVideo) apagarVideoOriginal(contexto context.Context, identificadorVideo uuid.UUID, chaveObjetoVideo string, agora time.Time) error {
	if erro := casoDeUso.armazenamento.ApagarObjeto(contexto, chaveObjetoVideo); erro != nil {
		return fmt.Errorf("%w: %w", ErroApagarOriginalAdiado, erro)
	}
	erro := casoDeUso.repositorio.AlterarVideo(contexto, identificadorVideo, func(video *dominio.Video) (bool, []EventoSaida, error) {
		return video.MarcarVideoOriginalApagado(agora), nil, nil
	})
	if erro != nil {
		return fmt.Errorf("%w: registrar a exclusao: %w", ErroApagarOriginalAdiado, erro)
	}
	return nil
}

// MarcarErro pede a notificacao, pela outbox, so quando a transicao para ERRO e confirmada:
// falhas repetidas ou atrasadas nao geram outro e-mail (DP01, RF08).
func (casoDeUso *AtualizarStatusVideo) MarcarErro(contexto context.Context, identificadorVideo uuid.UUID, motivo dominio.MotivoErro) error {
	agora := casoDeUso.obterAgora().UTC()
	return casoDeUso.repositorio.AlterarVideo(contexto, identificadorVideo, func(video *dominio.Video) (bool, []EventoSaida, error) {
		alterado, erro := video.MarcarErro(motivo, agora)
		if erro != nil || !alterado {
			return false, nil, erro
		}
		pedidoNotificacao, erro := novoEventoSaida(eventos.TipoNotificacaoSolicitada, eventos.NotificacaoSolicitada{
			IdentificadorVideo: video.Identificador,
			Email:              video.Dono.Email,
			NomeUsuario:        video.Dono.NomeUsuario,
			NomeArquivo:        video.NomeArquivo,
			Mensagem:           video.MotivoErro.Mensagem(),
		}, agora)
		if erro != nil {
			return false, nil, erro
		}
		return true, []EventoSaida{pedidoNotificacao}, nil
	})
}
