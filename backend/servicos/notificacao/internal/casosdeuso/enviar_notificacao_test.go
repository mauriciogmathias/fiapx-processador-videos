package casosdeuso

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/dominio"
)

var (
	momentoTeste = time.Date(2026, time.December, 22, 10, 0, 0, 0, time.FixedZone("BRT", -3*60*60))
	erroSmtp     = errors.New("smtp fora do ar")
)

// registroEmMemoria segue a regra da porta: so guarda a notificacao se o envio der certo.
type registroEmMemoria struct {
	momentos map[uuid.UUID]time.Time
}

func (registro *registroEmMemoria) RegistrarUmaVez(_ context.Context, identificadorNotificacao uuid.UUID, momento time.Time, enviar func() error) (bool, error) {
	if _, notificado := registro.momentos[identificadorNotificacao]; notificado {
		return false, nil
	}
	if erro := enviar(); erro != nil {
		return false, erro
	}
	registro.momentos[identificadorNotificacao] = momento
	return true, nil
}

type enviadorTeste struct {
	erro     error
	enviados []dominio.Email
}

func (enviador *enviadorTeste) Enviar(_ context.Context, email dominio.Email) error {
	if enviador.erro != nil {
		return enviador.erro
	}
	enviador.enviados = append(enviador.enviados, email)
	return nil
}

func montarCenario() (*EnviarNotificacao, *registroEmMemoria, *enviadorTeste) {
	registro, enviador := &registroEmMemoria{momentos: map[uuid.UUID]time.Time{}}, &enviadorTeste{}
	return NovoEnviarNotificacao(registro, enviador, func() time.Time { return momentoTeste }), registro, enviador
}

func montarNotificacao() dominio.NotificacaoVideo {
	return dominio.NotificacaoVideo{
		IdentificadorVideo: uuid.NewV7(), EmailDestinatario: "maria@exemplo.com", NomeUsuario: "maria", NomeArquivo: "aula.mp4", Status: dominio.StatusErro, MensagemErro: "falhou", LinkPagina: "http://localhost:8080/#/videos",
	}
}

func TestEnviarNotificacao(t *testing.T) {
	t.Run("deve enviar o e-mail e registrar o momento em UTC (RF08, RL10)", func(t *testing.T) {
		notificar, registro, enviador := montarCenario()
		notificacao := montarNotificacao()
		enviada, erro := notificar.Executar(context.Background(), notificacao)
		if erro != nil || !enviada || len(enviador.enviados) != 1 || enviador.enviados[0] != notificacao.MontarEmail() {
			t.Fatalf("enviada=%v erro=%v enviados=%+v", enviada, erro, enviador.enviados)
		}
		if registrado := registro.momentos[notificacao.IdentificadorVideo]; registrado != momentoTeste.UTC() {
			t.Fatalf("momento inesperado: %v", registrado)
		}
	})

	t.Run("deve enviar um so e-mail para o pedido repetido", func(t *testing.T) {
		notificar, _, enviador := montarCenario()
		notificacao := montarNotificacao()
		if _, erro := notificar.Executar(context.Background(), notificacao); erro != nil {
			t.Fatal(erro)
		}
		if enviada, erro := notificar.Executar(context.Background(), notificacao); enviada || erro != nil || len(enviador.enviados) != 1 {
			t.Fatalf("enviada=%v erro=%v quantidade=%d", enviada, erro, len(enviador.enviados))
		}
	})

	t.Run("deve enviar na nova tentativa quando a primeira falhou", func(t *testing.T) {
		notificar, _, enviador := montarCenario()
		notificacao := montarNotificacao()
		enviador.erro = erroSmtp
		if _, erro := notificar.Executar(context.Background(), notificacao); !errors.Is(erro, erroSmtp) {
			t.Fatalf("esperava a falha do SMTP, recebeu %v", erro)
		}
		enviador.erro = nil
		if enviada, erro := notificar.Executar(context.Background(), notificacao); !enviada || erro != nil {
			t.Fatalf("enviada=%v erro=%v", enviada, erro)
		}
	})

	t.Run("nao deve enviar nem registrar um pedido invalido", func(t *testing.T) {
		notificar, registro, enviador := montarCenario()
		notificacao := montarNotificacao()
		notificacao.EmailDestinatario = "sem arroba"
		if _, erro := notificar.Executar(context.Background(), notificacao); !errors.Is(erro, dominio.ErroNotificacaoInvalida) {
			t.Fatalf("esperava ErroNotificacaoInvalida, recebeu %v", erro)
		}
		if len(enviador.enviados) != 0 || len(registro.momentos) != 0 {
			t.Fatalf("enviados=%d registradas=%d", len(enviador.enviados), len(registro.momentos))
		}
	})
}
