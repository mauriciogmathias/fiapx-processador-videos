// Package execucao roda juntas as tarefas de longa duracao de um servico (servidor HTTP,
// consumidores, rotinas periodicas) e as encerra juntas.
package execucao

import (
	"context"
	"errors"
	"time"
)

// Tarefa roda ate o contexto acabar e so devolve erro se nao puder continuar.
type Tarefa func(contexto context.Context) error

// ExecutarJuntas para todas as tarefas quando o contexto acaba ou quando uma delas falha, para o
// servico sair e ser reiniciado em vez de ficar funcionando pela metade. Espera todas terminarem.
func ExecutarJuntas(contexto context.Context, tarefas ...Tarefa) error {
	contextoTarefas, pararTarefas := context.WithCancel(contexto)
	defer pararTarefas()
	resultados := make(chan error, len(tarefas))
	for _, tarefa := range tarefas {
		go func() {
			erro := tarefa(contextoTarefas)
			if erro != nil {
				pararTarefas()
			}
			resultados <- erro
		}()
	}
	errosTarefas := make([]error, 0, len(tarefas))
	for range tarefas {
		errosTarefas = append(errosTarefas, <-resultados)
	}
	return errors.Join(errosTarefas...)
}

// RepetirPeriodicamente roda a acao a cada intervalo ate o contexto acabar. A acao cuida dos
// proprios erros: uma falha passageira nao deve parar o servico.
func RepetirPeriodicamente(intervalo time.Duration, acao func(contexto context.Context)) Tarefa {
	return func(contexto context.Context) error {
		relogio := time.NewTicker(intervalo)
		defer relogio.Stop()
		for {
			select {
			case <-contexto.Done():
				return nil
			case <-relogio.C:
				acao(contexto)
			}
		}
	}
}
