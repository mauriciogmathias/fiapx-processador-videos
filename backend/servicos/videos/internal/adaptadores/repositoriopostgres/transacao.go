package repositoriopostgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// executarEmTransacao confirma se a operacao terminou sem erro e desfaz caso contrario, juntando
// a falha do desfazer, se houver, ao erro original.
func executarEmTransacao(contexto context.Context, banco *sql.DB, operacao func(transacao *sql.Tx) error) error {
	transacao, erro := banco.BeginTx(contexto, nil)
	if erro != nil {
		return fmt.Errorf("iniciar transacao: %w", erro)
	}
	if erro := operacao(transacao); erro != nil {
		if erroDesfazer := transacao.Rollback(); erroDesfazer != nil {
			return errors.Join(erro, fmt.Errorf("desfazer transacao: %w", erroDesfazer))
		}
		return erro
	}
	if erro := transacao.Commit(); erro != nil {
		return fmt.Errorf("confirmar transacao: %w", erro)
	}
	return nil
}
