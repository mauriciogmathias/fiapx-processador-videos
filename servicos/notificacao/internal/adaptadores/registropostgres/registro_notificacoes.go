// Package registropostgres guarda no schema notificacao do PostgreSQL quais notificacoes ja
// foram enviadas.
package registropostgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
	"uuid"
)

const sqlRegistrarNotificacao = `INSERT INTO notificacoes_enviadas (id_notificacao, enviada_em)
VALUES ($1, $2)
ON CONFLICT DO NOTHING`

type RegistroNotificacoesPostgres struct {
	banco *sql.DB
}

func NovoRegistroNotificacoesPostgres(banco *sql.DB) *RegistroNotificacoesPostgres {
	return &RegistroNotificacoesPostgres{banco: banco}
}

// RegistrarUmaVez insere antes de enviar e so confirma a transacao depois do envio. Enquanto ela
// esta aberta, a chave primaria faz outra replica com o mesmo aviso esperar: consultar primeiro e
// gravar depois deixaria as duas enviarem.
func (registro *RegistroNotificacoesPostgres) RegistrarUmaVez(contexto context.Context, identificadorNotificacao uuid.UUID, momento time.Time, enviar func() error) (enviada bool, erroFinal error) {
	transacao, erro := registro.banco.BeginTx(contexto, nil)
	if erro != nil {
		return false, fmt.Errorf("abrir a transacao da notificacao: %w", erro)
	}
	defer func() {
		if erro := transacao.Rollback(); erro != nil && !errors.Is(erro, sql.ErrTxDone) {
			erroFinal = errors.Join(erroFinal, fmt.Errorf("desfazer o registro da notificacao: %w", erro))
		}
	}()
	resultado, erro := transacao.ExecContext(contexto, sqlRegistrarNotificacao, identificadorNotificacao.String(), momento)
	if erro != nil {
		return false, fmt.Errorf("registrar a notificacao: %w", erro)
	}
	linhasInseridas, erro := resultado.RowsAffected()
	if erro != nil {
		return false, fmt.Errorf("contar linhas inseridas: %w", erro)
	}
	if linhasInseridas == 0 {
		return false, nil
	}
	if erro := enviar(); erro != nil {
		return false, erro
	}
	if erro := transacao.Commit(); erro != nil {
		return false, fmt.Errorf("confirmar o registro da notificacao: %w", erro)
	}
	return true, nil
}
