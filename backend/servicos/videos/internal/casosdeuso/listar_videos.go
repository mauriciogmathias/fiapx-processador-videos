package casosdeuso

import (
	"context"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

// ListarVideos devolve so os videos do usuario do token (RL03).
type ListarVideos struct {
	repositorio RepositorioVideos
}

func NovoListarVideos(repositorio RepositorioVideos) *ListarVideos {
	return &ListarVideos{repositorio: repositorio}
}

func (casoDeUso *ListarVideos) Executar(contexto context.Context, identificadorUsuario uuid.UUID) ([]dominio.Video, error) {
	return casoDeUso.repositorio.ListarDoUsuario(contexto, identificadorUsuario)
}
