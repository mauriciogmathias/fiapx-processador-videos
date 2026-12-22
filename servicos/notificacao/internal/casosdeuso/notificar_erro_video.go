package casosdeuso

import (
	"context"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/notificacao/internal/dominio"
)

type NotificarErroVideo struct {
	registro   RegistroNotificacoes
	enviador   EnviadorEmail
	obterAgora func() time.Time
}

func NovoNotificarErroVideo(registro RegistroNotificacoes, enviador EnviadorEmail, obterAgora func() time.Time) *NotificarErroVideo {
	return &NotificarErroVideo{registro: registro, enviador: enviador, obterAgora: obterAgora}
}

// Executar devolve false quando o video ja tinha sido notificado. A garantia e "pelo menos uma
// vez": se o servico cair entre enviar e gravar o registro, o e-mail sai de novo (ADR 0004).
func (casoDeUso *NotificarErroVideo) Executar(contexto context.Context, notificacao dominio.Notificacao) (enviada bool, erro error) {
	if erro := notificacao.Validar(); erro != nil {
		return false, erro
	}
	return casoDeUso.registro.RegistrarUmaVez(contexto, notificacao.IdentificadorVideo, casoDeUso.obterAgora().UTC(), func() error {
		return casoDeUso.enviador.Enviar(contexto, notificacao)
	})
}
