package repositoriopostgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
)

const (
	sqlTentarTravar = `SELECT pg_try_advisory_lock(hashtext($1))`
	sqlLiberarTrava = `SELECT pg_advisory_unlock(hashtext($1))`
)

// TravaExclusivaPostgres usa um advisory lock de sessao: so uma replica executa a acao por vez,
// e as outras pulam o ciclo em vez de esperar (ADR 0013).
type TravaExclusivaPostgres struct {
	banco     *sql.DB
	nomeTrava string
}

func NovaTravaExclusivaPostgres(banco *sql.DB, nomeTrava string) *TravaExclusivaPostgres {
	return &TravaExclusivaPostgres{banco: banco, nomeTrava: nomeTrava}
}

func (trava *TravaExclusivaPostgres) ExecutarComExclusividade(contexto context.Context, acao func(contexto context.Context) error) (executou bool, erroFinal error) {
	// A trava pertence a sessao: tentar, executar e liberar usam a mesma conexao.
	conexao, erro := trava.banco.Conn(contexto)
	if erro != nil {
		return false, fmt.Errorf("obter conexao para a trava: %w", erro)
	}
	defer func() {
		if erro := conexao.Close(); erro != nil {
			erroFinal = errors.Join(erroFinal, fmt.Errorf("devolver a conexao da trava: %w", erro))
		}
	}()
	var obteve bool
	if erro := conexao.QueryRowContext(contexto, sqlTentarTravar, trava.nomeTrava).Scan(&obteve); erro != nil {
		return false, fmt.Errorf("tentar obter a trava %s: %w", trava.nomeTrava, erro)
	}
	if !obteve {
		return false, nil
	}
	erroAcao := acao(contexto)
	return true, errors.Join(erroAcao, trava.liberar(context.WithoutCancel(contexto), conexao))
}

// liberar descarta a conexao quando nao consegue soltar a trava: devolvida ao pool ainda
// travada, ela impediria as outras replicas de limpar.
func (trava *TravaExclusivaPostgres) liberar(contexto context.Context, conexao *sql.Conn) error {
	var liberou bool
	erro := conexao.QueryRowContext(contexto, sqlLiberarTrava, trava.nomeTrava).Scan(&liberou)
	if erro == nil && liberou {
		return nil
	}
	if erro == nil {
		erro = errors.New("a sessao nao tinha a trava")
	}
	erroDescarte := conexao.Raw(func(any) error { return driver.ErrBadConn })
	if !errors.Is(erroDescarte, driver.ErrBadConn) {
		erro = errors.Join(erro, erroDescarte)
	}
	return fmt.Errorf("liberar a trava %s: %w", trava.nomeTrava, erro)
}
