package mensageriaeventos

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
)

// ErroEventoNaoPublicado ja saiu no log, com o rastro do evento: quem o recebe nao precisa registrar de
// novo.
var ErroEventoNaoPublicado = errors.New("evento da outbox nao publicado")

type publicadorMensagens interface {
	Publicar(contexto context.Context, mensagem mensageria.Mensagem) error
}

// PublicadorEventos publica cada evento da outbox com o message-id igual ao idEvento, que os
// consumidores usam para reconhecer repeticoes.
type PublicadorEventos struct {
	publicador  publicadorMensagens
	registrador *slog.Logger
}

func NovoPublicadorEventos(publicador publicadorMensagens, registrador *slog.Logger) *PublicadorEventos {
	return &PublicadorEventos{publicador: publicador, registrador: registrador}
}

func (publicadorEventos *PublicadorEventos) Publicar(contexto context.Context, evento casosdeuso.EventoSaida) error {
	erro := publicadorEventos.publicador.Publicar(contexto, mensageria.Mensagem{
		Identificador:   evento.IdentificadorEvento.String(),
		ChaveRoteamento: evento.ChaveRoteamento,
		Corpo:           evento.Conteudo,
	})
	if erro == nil {
		return nil
	}
	// No encerramento a publicacao e interrompida de proposito, e o evento continua na outbox.
	if contexto.Err() == nil {
		publicadorEventos.registrador.WarnContext(contexto, "evento da outbox nao publicado; sera tentado de novo",
			"idEvento", evento.IdentificadorEvento, "tipo", evento.ChaveRoteamento, "erro", erro)
	}
	return fmt.Errorf("%w: %w", ErroEventoNaoPublicado, erro)
}
