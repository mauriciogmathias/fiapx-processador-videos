// Package casosdeuso envia cada notificacao por e-mail uma unica vez.
package casosdeuso

import (
	"context"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/dominio"
)

// RegistroNotificacoes guarda quais notificacoes ja sairam. RegistrarUmaVez so chama enviar se a
// notificacao ainda nao saiu, e so grava o registro se enviar der certo. Outra chamada para a mesma
// notificacao espera a primeira terminar.
type RegistroNotificacoes interface {
	RegistrarUmaVez(contexto context.Context, identificadorNotificacao uuid.UUID, momento time.Time, enviar func() error) (enviada bool, erro error)
}

type EnviadorEmail interface {
	Enviar(contexto context.Context, email dominio.Email) error
}
