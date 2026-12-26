// Package casosdeuso orquestra o cadastro, o login e a recuperacao de senha. Depende so do dominio e das portas
// abaixo, implementadas pelos adaptadores.
package casosdeuso

import (
	"context"
	"errors"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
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

// ErroEnvioLinkIndisponivel indica que o link nao pode ser enviado agora; vale pedir de novo.
var ErroEnvioLinkIndisponivel = errors.New("envio do link de senha nova indisponivel")

// PublicadorLinkSenha pede o e-mail com o link; so devolve nil depois de o pedido estar garantido.
type PublicadorLinkSenha interface {
	PublicarLink(contexto context.Context, usuario dominio.Usuario, codigo string, expiraEm time.Time) error
}
