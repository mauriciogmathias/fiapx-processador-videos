package casosdeuso

import (
	"context"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/dominio"
)

// AtualizarStatusVideo aplica os eventos do processador a maquina de estados. Eventos
// repetidos ou atrasados nao gravam nada (ADR 0004).
type AtualizarStatusVideo struct {
	repositorio RepositorioVideos
	obterAgora  func() time.Time
}

func NovoAtualizarStatusVideo(repositorio RepositorioVideos, obterAgora func() time.Time) *AtualizarStatusVideo {
	return &AtualizarStatusVideo{repositorio: repositorio, obterAgora: obterAgora}
}

func (casoDeUso *AtualizarStatusVideo) MarcarProcessando(contexto context.Context, identificadorVideo uuid.UUID) error {
	agora := casoDeUso.obterAgora().UTC()
	return casoDeUso.repositorio.AlterarVideo(contexto, identificadorVideo, func(video *dominio.Video) (bool, []EventoSaida, error) {
		return video.MarcarProcessando(agora), nil, nil
	})
}

func (casoDeUso *AtualizarStatusVideo) MarcarConcluido(contexto context.Context, identificadorVideo uuid.UUID, chaveObjetoZip string, quantidadeFrames int) error {
	agora := casoDeUso.obterAgora().UTC()
	return casoDeUso.repositorio.AlterarVideo(contexto, identificadorVideo, func(video *dominio.Video) (bool, []EventoSaida, error) {
		alterado, erro := video.MarcarConcluido(chaveObjetoZip, quantidadeFrames, agora)
		return alterado, nil, erro
	})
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
