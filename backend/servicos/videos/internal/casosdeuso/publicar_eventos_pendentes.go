package casosdeuso

import "context"

// PublicarEventosPendentes leva os eventos da outbox ao broker. Um evento recusado continua
// pendente e e tentado de novo na proxima execucao; os consumidores sao idempotentes, entao
// publicar de novo um evento ja aceito nao causa problema.
type PublicarEventosPendentes struct {
	repositorio RepositorioOutbox
	publicador  PublicadorEventos
	tamanhoLote int
}

func NovoPublicarEventosPendentes(repositorio RepositorioOutbox, publicador PublicadorEventos, tamanhoLote int) *PublicarEventosPendentes {
	return &PublicarEventosPendentes{repositorio: repositorio, publicador: publicador, tamanhoLote: tamanhoLote}
}

// Executar publica lotes ate esvaziar a outbox e devolve quantos eventos foram publicados.
func (casoDeUso *PublicarEventosPendentes) Executar(contexto context.Context) (int, error) {
	totalPublicados := 0
	for {
		publicadosNoLote, erro := casoDeUso.repositorio.PublicarPendentes(contexto, casoDeUso.tamanhoLote, casoDeUso.publicador.Publicar)
		totalPublicados += publicadosNoLote
		if erro != nil || publicadosNoLote < casoDeUso.tamanhoLote {
			return totalPublicados, erro
		}
	}
}
