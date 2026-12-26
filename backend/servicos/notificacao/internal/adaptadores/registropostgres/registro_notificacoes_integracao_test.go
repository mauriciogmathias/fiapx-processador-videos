package registropostgres

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/bancodedados/bancodetestes"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/migracoes"
	migracoesnotificacao "github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/migracoes"
)

var momentoTeste = time.Date(2026, time.December, 22, 10, 0, 0, 0, time.UTC)

func montarRegistro(t *testing.T) *RegistroNotificacoesPostgres {
	t.Helper()
	banco := bancodetestes.AbrirEmSchemaTemporario(t)
	migracoesLidas, erro := migracoes.LerMigracoes(migracoesnotificacao.Arquivos)
	if erro != nil {
		t.Fatalf("ler migracoes: %v", erro)
	}
	if erro := migracoes.AplicarMigracoes(context.Background(), banco, "notificacao-teste", migracoesLidas); erro != nil {
		t.Fatalf("aplicar migracoes: %v", erro)
	}
	return NovoRegistroNotificacoesPostgres(banco)
}

func enviarComSucesso() error { return nil }

func TestRegistrarUmaVez(t *testing.T) {
	contexto := context.Background()

	t.Run("deve enviar na primeira vez e gravar o momento", func(t *testing.T) {
		registro, video := montarRegistro(t), uuid.NewV7()
		if enviada, erro := registro.RegistrarUmaVez(contexto, video, momentoTeste, enviarComSucesso); !enviada || erro != nil {
			t.Fatalf("enviada=%v erro=%v", enviada, erro)
		}
		var enviadaEm time.Time
		if erro := registro.banco.QueryRowContext(contexto, "SELECT enviada_em FROM notificacoes_enviadas WHERE id_notificacao = $1", video.String()).Scan(&enviadaEm); erro != nil {
			t.Fatal(erro)
		}
		if !enviadaEm.Equal(momentoTeste) {
			t.Fatalf("momento inesperado: %v", enviadaEm)
		}
	})

	t.Run("nao deve chamar o envio para um video ja notificado", func(t *testing.T) {
		registro, video := montarRegistro(t), uuid.NewV7()
		if _, erro := registro.RegistrarUmaVez(contexto, video, momentoTeste, enviarComSucesso); erro != nil {
			t.Fatal(erro)
		}
		enviada, erro := registro.RegistrarUmaVez(contexto, video, momentoTeste, func() error {
			t.Error("o envio nao devia ser chamado de novo")
			return nil
		})
		if enviada || erro != nil {
			t.Fatalf("enviada=%v erro=%v", enviada, erro)
		}
	})

	t.Run("deve deixar o video livre para nova tentativa quando o envio falha", func(t *testing.T) {
		registro, video := montarRegistro(t), uuid.NewV7()
		erroEnvio := errors.New("smtp fora do ar")
		if enviada, erro := registro.RegistrarUmaVez(contexto, video, momentoTeste, func() error { return erroEnvio }); enviada || !errors.Is(erro, erroEnvio) {
			t.Fatalf("enviada=%v erro=%v", enviada, erro)
		}
		if enviada, erro := registro.RegistrarUmaVez(contexto, video, momentoTeste, enviarComSucesso); !enviada || erro != nil {
			t.Fatalf("a nova tentativa devia enviar: enviada=%v erro=%v", enviada, erro)
		}
	})

	t.Run("deve enviar uma so vez quando varias replicas recebem o mesmo video ao mesmo tempo", func(t *testing.T) {
		registro, video := montarRegistro(t), uuid.NewV7()
		const quantidadeReplicas = 5
		var quantidadeEnvios atomic.Int32
		var grupoReplicas sync.WaitGroup
		for range quantidadeReplicas {
			grupoReplicas.Go(func() {
				_, erro := registro.RegistrarUmaVez(contexto, video, momentoTeste, func() error {
					quantidadeEnvios.Add(1)
					// Mantem a transacao aberta enquanto as outras replicas chegam.
					time.Sleep(100 * time.Millisecond)
					return nil
				})
				if erro != nil {
					t.Errorf("registrar: %v", erro)
				}
			})
		}
		grupoReplicas.Wait()
		if quantidadeEnvios.Load() != 1 {
			t.Fatalf("esperava 1 envio, houve %d", quantidadeEnvios.Load())
		}
	})
}
