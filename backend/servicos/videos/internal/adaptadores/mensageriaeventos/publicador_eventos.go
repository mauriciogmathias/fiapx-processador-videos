package mensageriaeventos

import (
	"context"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
)

type publicadorMensagens interface {
	Publicar(contexto context.Context, mensagem mensageria.Mensagem) error
}

// PublicadorEventos publica cada evento da outbox com o message-id igual ao idEvento, que os
// consumidores usam para reconhecer repeticoes.
type PublicadorEventos struct {
	publicador publicadorMensagens
}

func NovoPublicadorEventos(publicador publicadorMensagens) *PublicadorEventos {
	return &PublicadorEventos{publicador: publicador}
}

func (publicadorEventos *PublicadorEventos) Publicar(contexto context.Context, evento casosdeuso.EventoSaida) error {
	return publicadorEventos.publicador.Publicar(contexto, mensageria.Mensagem{
		Identificador:   evento.IdentificadorEvento.String(),
		ChaveRoteamento: evento.ChaveRoteamento,
		Corpo:           evento.Conteudo,
	})
}
