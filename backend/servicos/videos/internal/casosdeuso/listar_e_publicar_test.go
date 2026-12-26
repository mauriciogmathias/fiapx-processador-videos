package casosdeuso

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

func TestListarVideos(t *testing.T) {
	t.Run("deve devolver so os videos do usuario pedido", func(t *testing.T) {
		repositorio := novoRepositorioVideosEmMemoria()
		videoDaMaria := dominio.NovoVideoRecebido(uuid.NewV7(), donoEnvio, "a.mp4", 1, "videos/a.mp4", momentoFixo)
		outroDono := dominio.Dono{IdentificadorUsuario: uuid.NewV7(), NomeUsuario: "joao", Email: "joao@exemplo.com"}
		videoDoJoao := dominio.NovoVideoRecebido(uuid.NewV7(), outroDono, "b.mp4", 1, "videos/b.mp4", momentoFixo)
		repositorio.videos[videoDaMaria.Identificador] = videoDaMaria
		repositorio.videos[videoDoJoao.Identificador] = videoDoJoao

		videos, erro := NovoListarVideos(repositorio).Executar(context.Background(), donoEnvio.IdentificadorUsuario)
		if erro != nil || len(videos) != 1 || videos[0].Identificador != videoDaMaria.Identificador {
			t.Fatalf("listagem inesperada: %+v %v", videos, erro)
		}
	})
}

func novosEventosPendentes(quantidade int) []EventoSaida {
	pendentes := make([]EventoSaida, quantidade)
	for indice := range pendentes {
		pendentes[indice] = EventoSaida{IdentificadorEvento: uuid.NewV7(), ChaveRoteamento: "video.enviado"}
	}
	return pendentes
}

func TestPublicarEventosPendentes(t *testing.T) {
	const tamanhoLote = 2

	t.Run("deve publicar lote apos lote ate esvaziar a outbox, na ordem", func(t *testing.T) {
		pendentes := novosEventosPendentes(5)
		repositorio := &repositorioOutboxEmMemoria{pendentes: slices.Clone(pendentes)}
		publicador := &publicadorEmMemoria{}
		publicados, erro := NovoPublicarEventosPendentes(repositorio, publicador, tamanhoLote).Executar(context.Background())
		if erro != nil || publicados != 5 || len(repositorio.pendentes) != 0 {
			t.Fatalf("publicados=%d erro=%v restantes=%d", publicados, erro, len(repositorio.pendentes))
		}
		for indice, evento := range publicador.publicados {
			if evento.IdentificadorEvento != pendentes[indice].IdentificadorEvento {
				t.Fatalf("ordem trocada na posicao %d", indice)
			}
		}
	})

	t.Run("deve parar no evento recusado e deixa-lo pendente", func(t *testing.T) {
		repositorio := &repositorioOutboxEmMemoria{pendentes: novosEventosPendentes(5)}
		publicador := &publicadorEmMemoria{recusarAPartirDe: 3, erroRecusa: errors.New("broker recusou")}
		publicados, erro := NovoPublicarEventosPendentes(repositorio, publicador, tamanhoLote).Executar(context.Background())
		if erro == nil || publicados != 3 || len(repositorio.pendentes) != 2 {
			t.Fatalf("publicados=%d erro=%v restantes=%d", publicados, erro, len(repositorio.pendentes))
		}
	})

	t.Run("nao deve fazer nada com a outbox vazia", func(t *testing.T) {
		publicados, erro := NovoPublicarEventosPendentes(&repositorioOutboxEmMemoria{}, &publicadorEmMemoria{}, tamanhoLote).Executar(context.Background())
		if erro != nil || publicados != 0 {
			t.Fatalf("publicados=%d erro=%v", publicados, erro)
		}
	})
}
