package casosdeuso

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/notificacao/internal/dominio"
)

var (
	momentoTeste = time.Date(2026, time.December, 22, 10, 0, 0, 0, time.FixedZone("BRT", -3*60*60))
	erroSmtp     = errors.New("smtp fora do ar")
)

// registroEmMemoria segue a regra da porta: so guarda o video se o envio der certo.
type registroEmMemoria struct {
	momentos map[uuid.UUID]time.Time
}

func (registro *registroEmMemoria) RegistrarUmaVez(_ context.Context, identificadorVideo uuid.UUID, momento time.Time, enviar func() error) (bool, error) {
	if _, notificado := registro.momentos[identificadorVideo]; notificado {
		return false, nil
	}
	if erro := enviar(); erro != nil {
		return false, erro
	}
	registro.momentos[identificadorVideo] = momento
	return true, nil
}

type enviadorTeste struct {
	erro     error
	enviadas []dominio.Notificacao
}

func (enviador *enviadorTeste) Enviar(_ context.Context, notificacao dominio.Notificacao) error {
	if enviador.erro != nil {
		return enviador.erro
	}
	enviador.enviadas = append(enviador.enviadas, notificacao)
	return nil
}

func montarCenario() (*NotificarVideoFinalizado, *registroEmMemoria, *enviadorTeste) {
	registro, enviador := &registroEmMemoria{momentos: map[uuid.UUID]time.Time{}}, &enviadorTeste{}
	return NovoNotificarVideoFinalizado(registro, enviador, func() time.Time { return momentoTeste }), registro, enviador
}

func montarNotificacao() dominio.Notificacao {
	return dominio.Notificacao{
		IdentificadorVideo: uuid.NewV7(), EmailDestinatario: "maria@exemplo.com", NomeUsuario: "maria", NomeArquivo: "aula.mp4", Status: dominio.StatusErro, MensagemErro: "falhou",
	}
}

func TestNotificarVideoFinalizado(t *testing.T) {
	t.Run("deve enviar o e-mail e registrar o momento em UTC (RF08, RL10)", func(t *testing.T) {
		notificar, registro, enviador := montarCenario()
		notificacao := montarNotificacao()
		enviada, erro := notificar.Executar(context.Background(), notificacao)
		if erro != nil || !enviada || len(enviador.enviadas) != 1 || enviador.enviadas[0] != notificacao {
			t.Fatalf("enviada=%v erro=%v enviadas=%+v", enviada, erro, enviador.enviadas)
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
		if enviada, erro := notificar.Executar(context.Background(), notificacao); enviada || erro != nil || len(enviador.enviadas) != 1 {
			t.Fatalf("enviada=%v erro=%v quantidade=%d", enviada, erro, len(enviador.enviadas))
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
		if len(enviador.enviadas) != 0 || len(registro.momentos) != 0 {
			t.Fatalf("enviadas=%d registradas=%d", len(enviador.enviadas), len(registro.momentos))
		}
	})
}
