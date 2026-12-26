package execucao

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

const intervaloTeste = 5 * time.Millisecond

func aguardarFim(contexto context.Context) error {
	<-contexto.Done()
	return nil
}

func TestExecutarJuntas(t *testing.T) {
	t.Run("deve parar todas as tarefas quando uma falha e devolver o erro dela", func(t *testing.T) {
		erroTarefa := errors.New("conexao perdida")
		erro := ExecutarJuntas(context.Background(), aguardarFim, aguardarFim, func(context.Context) error { return erroTarefa })
		if !errors.Is(erro, erroTarefa) {
			t.Fatalf("esperava o erro da tarefa, recebeu %v", erro)
		}
	})

	t.Run("deve parar todas as tarefas sem erro quando o contexto acaba", func(t *testing.T) {
		contexto, cancelar := context.WithCancel(context.Background())
		var tarefasEncerradas atomic.Int32
		contarAoEncerrar := func(contexto context.Context) error {
			<-contexto.Done()
			tarefasEncerradas.Add(1)
			return nil
		}
		cancelar()
		if erro := ExecutarJuntas(contexto, contarAoEncerrar, contarAoEncerrar); erro != nil || tarefasEncerradas.Load() != 2 {
			t.Fatalf("erro=%v encerradas=%d", erro, tarefasEncerradas.Load())
		}
	})

	t.Run("deve juntar os erros de todas as tarefas que falharem", func(t *testing.T) {
		primeiro, segundo := errors.New("primeiro"), errors.New("segundo")
		erro := ExecutarJuntas(context.Background(),
			func(context.Context) error { return primeiro },
			func(contexto context.Context) error { <-contexto.Done(); return segundo })
		if !errors.Is(erro, primeiro) || !errors.Is(erro, segundo) {
			t.Fatalf("esperava os dois erros, recebeu %v", erro)
		}
	})
}

func TestRepetirPeriodicamente(t *testing.T) {
	t.Run("deve repetir a acao ate o contexto acabar e entao terminar sem erro", func(t *testing.T) {
		contexto, cancelar := context.WithCancel(context.Background())
		var execucoes atomic.Int32
		tarefa := RepetirPeriodicamente(intervaloTeste, func(context.Context) {
			if execucoes.Add(1) == 3 {
				cancelar()
			}
		})
		if erro := tarefa(contexto); erro != nil || execucoes.Load() < 3 {
			t.Fatalf("erro=%v execucoes=%d", erro, execucoes.Load())
		}
	})
}
