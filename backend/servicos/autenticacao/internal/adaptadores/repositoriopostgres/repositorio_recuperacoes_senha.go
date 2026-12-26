package repositoriopostgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

const sqlSalvarRecuperacaoSenha = `INSERT INTO recuperacoes_senha (id_usuario, hash_codigo, criada_em, expira_em)
VALUES ($1, $2, $3, $4)
ON CONFLICT (id_usuario) DO UPDATE
SET hash_codigo = EXCLUDED.hash_codigo, criada_em = EXCLUDED.criada_em, expira_em = EXCLUDED.expira_em`

// Um comando so: se dois pedidos chegam com o mesmo codigo, o DELETE trava a linha, e o segundo ja
// nao a encontra.
const sqlRedefinirSenha = `WITH recuperacao_usada AS (
    DELETE FROM recuperacoes_senha
    WHERE hash_codigo = $1 AND expira_em > $3
    RETURNING id_usuario
)
UPDATE usuarios
SET hash_senha = $2
FROM recuperacao_usada
WHERE usuarios.id = recuperacao_usada.id_usuario`

type RepositorioRecuperacoesSenhaPostgres struct {
	banco *sql.DB
}

func NovoRepositorioRecuperacoesSenhaPostgres(banco *sql.DB) *RepositorioRecuperacoesSenhaPostgres {
	return &RepositorioRecuperacoesSenhaPostgres{banco: banco}
}

func (repositorio *RepositorioRecuperacoesSenhaPostgres) Salvar(contexto context.Context, recuperacao dominio.RecuperacaoSenha) error {
	if _, erro := repositorio.banco.ExecContext(contexto, sqlSalvarRecuperacaoSenha,
		recuperacao.IdentificadorUsuario.String(), recuperacao.HashCodigo, recuperacao.CriadaEm, recuperacao.ExpiraEm); erro != nil {
		return fmt.Errorf("gravar a recuperacao de senha: %w", erro)
	}
	return nil
}

func (repositorio *RepositorioRecuperacoesSenhaPostgres) RedefinirSenha(contexto context.Context, hashCodigo string, novoHashSenha string, agora time.Time) error {
	resultado, erro := repositorio.banco.ExecContext(contexto, sqlRedefinirSenha, hashCodigo, novoHashSenha, agora)
	if erro != nil {
		return fmt.Errorf("trocar a senha: %w", erro)
	}
	linhasAlteradas, erro := resultado.RowsAffected()
	if erro != nil {
		return fmt.Errorf("contar linhas alteradas: %w", erro)
	}
	if linhasAlteradas == 0 {
		return dominio.ErroLinkSenhaInvalido
	}
	return nil
}
