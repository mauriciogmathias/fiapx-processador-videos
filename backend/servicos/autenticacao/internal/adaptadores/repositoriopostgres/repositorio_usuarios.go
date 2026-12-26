// Package repositoriopostgres guarda os usuarios no schema autenticacao do PostgreSQL. Usa so
// database/sql: o driver e escolhido na infraestrutura.
package repositoriopostgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

// ON CONFLICT DO NOTHING, sem alvo, cobre as duas unicidades (nome e lower(email)) sem
// depender dos codigos de erro do driver.
const sqlInserirUsuario = `INSERT INTO usuarios (id, nome_usuario, email, hash_senha, criado_em)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT DO NOTHING`

const sqlVerificarConflito = `SELECT
    EXISTS (SELECT 1 FROM usuarios WHERE nome_usuario = $1),
    EXISTS (SELECT 1 FROM usuarios WHERE lower(email) = lower($2))`

const (
	sqlBuscarPorNomeUsuario = `SELECT id, nome_usuario, email, hash_senha, criado_em
FROM usuarios
WHERE nome_usuario = $1`
	sqlBuscarPorEmail = `SELECT id, nome_usuario, email, hash_senha, criado_em
FROM usuarios
WHERE lower(email) = lower($1)`
)

type RepositorioUsuariosPostgres struct {
	banco *sql.DB
}

func NovoRepositorioUsuariosPostgres(banco *sql.DB) *RepositorioUsuariosPostgres {
	return &RepositorioUsuariosPostgres{banco: banco}
}

func (repositorio *RepositorioUsuariosPostgres) Inserir(contexto context.Context, usuario dominio.Usuario) error {
	resultado, erro := repositorio.banco.ExecContext(contexto, sqlInserirUsuario,
		usuario.Identificador.String(), usuario.NomeUsuario, usuario.Email, usuario.HashSenha, usuario.CriadoEm)
	if erro != nil {
		return fmt.Errorf("inserir usuario: %w", erro)
	}
	linhasInseridas, erro := resultado.RowsAffected()
	if erro != nil {
		return fmt.Errorf("contar linhas inseridas: %w", erro)
	}
	if linhasInseridas == 1 {
		return nil
	}
	return repositorio.identificarConflito(contexto, usuario)
}

func (repositorio *RepositorioUsuariosPostgres) identificarConflito(contexto context.Context, usuario dominio.Usuario) error {
	var nomeUsuarioEmUso, emailEmUso bool
	if erro := repositorio.banco.QueryRowContext(contexto, sqlVerificarConflito, usuario.NomeUsuario, usuario.Email).
		Scan(&nomeUsuarioEmUso, &emailEmUso); erro != nil {
		return fmt.Errorf("identificar conflito do cadastro: %w", erro)
	}
	switch {
	case nomeUsuarioEmUso:
		return dominio.ErroNomeUsuarioEmUso
	case emailEmUso:
		return dominio.ErroEmailEmUso
	default:
		return errors.New("o cadastro conflitou com um usuario que nao foi encontrado")
	}
}

func (repositorio *RepositorioUsuariosPostgres) BuscarPorNomeUsuario(contexto context.Context, nomeUsuario string) (dominio.Usuario, error) {
	return repositorio.buscar(contexto, sqlBuscarPorNomeUsuario, nomeUsuario)
}

func (repositorio *RepositorioUsuariosPostgres) BuscarPorEmail(contexto context.Context, email string) (dominio.Usuario, error) {
	return repositorio.buscar(contexto, sqlBuscarPorEmail, email)
}

func (repositorio *RepositorioUsuariosPostgres) buscar(contexto context.Context, consulta string, valorBuscado string) (dominio.Usuario, error) {
	var identificadorTexto string
	var usuario dominio.Usuario
	erro := repositorio.banco.QueryRowContext(contexto, consulta, valorBuscado).
		Scan(&identificadorTexto, &usuario.NomeUsuario, &usuario.Email, &usuario.HashSenha, &usuario.CriadoEm)
	if errors.Is(erro, sql.ErrNoRows) {
		return dominio.Usuario{}, dominio.ErroUsuarioNaoEncontrado
	}
	if erro != nil {
		return dominio.Usuario{}, fmt.Errorf("buscar usuario: %w", erro)
	}
	usuario.Identificador, erro = uuid.Parse(identificadorTexto)
	if erro != nil {
		return dominio.Usuario{}, fmt.Errorf("ler identificador do usuario: %w", erro)
	}
	usuario.CriadoEm = usuario.CriadoEm.UTC()
	return usuario, nil
}
