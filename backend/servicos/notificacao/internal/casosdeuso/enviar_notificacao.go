package casosdeuso

import (
	"context"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/dominio"
)

type EnviarNotificacao struct {
	registro   RegistroNotificacoes
	enviador   EnviadorEmail
	obterAgora func() time.Time
}

func NovoEnviarNotificacao(registro RegistroNotificacoes, enviador EnviadorEmail, obterAgora func() time.Time) *EnviarNotificacao {
	return &EnviarNotificacao{registro: registro, enviador: enviador, obterAgora: obterAgora}
}

// Executar devolve false quando o e-mail daquela notificacao ja tinha saido. A garantia e "pelo menos uma
// vez": se o servico cair entre enviar e gravar o registro, o e-mail sai de novo (ADR 0004).
func (casoDeUso *EnviarNotificacao) Executar(contexto context.Context, notificacao dominio.Notificacao) (enviada bool, erro error) {
	if erro := notificacao.Validar(); erro != nil {
		return false, erro
	}
	email := notificacao.MontarEmail()
	return casoDeUso.registro.RegistrarUmaVez(contexto, email.Identificador, casoDeUso.obterAgora().UTC(), func() error {
		return casoDeUso.enviador.Enviar(contexto, email)
	})
}
