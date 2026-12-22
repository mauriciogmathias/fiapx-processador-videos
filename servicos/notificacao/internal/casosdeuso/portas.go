// Package casosdeuso avisa o dono do video finalizado uma unica vez por video.
package casosdeuso

import (
	"context"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/notificacao/internal/dominio"
)

// RegistroNotificacoes guarda quais videos ja foram notificados. RegistrarUmaVez so chama enviar
// se o video ainda nao foi notificado, e so grava o registro se enviar der certo. Outra chamada
// para o mesmo video espera a primeira terminar.
type RegistroNotificacoes interface {
	RegistrarUmaVez(contexto context.Context, identificadorVideo uuid.UUID, momento time.Time, enviar func() error) (enviada bool, erro error)
}

type EnviadorEmail interface {
	Enviar(contexto context.Context, notificacao dominio.Notificacao) error
}
