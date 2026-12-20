// Package casosdeuso orquestra o cadastro e o login. Depende so do dominio e das portas
// abaixo, implementadas pelos adaptadores.
package casosdeuso

import (
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/autenticacao/internal/dominio"
)

// ServicoSenhas calcula e confere o hash de senha (ADR 0006).
type ServicoSenhas interface {
	GerarHash(senha string) (string, error)
	// VerificarSenha devolve false, sem erro, quando a senha nao confere.
	VerificarSenha(senha string, hashSenha string) (bool, error)
}

type TokenAcesso struct {
	Token    string
	ExpiraEm time.Time
}

// EmissorToken assina o token de acesso do usuario autenticado (ADR 0007).
type EmissorToken interface {
	Emitir(usuario dominio.Usuario) (TokenAcesso, error)
}
