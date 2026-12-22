// Package dominio guarda as regras do cadastro e do login (RF06, RL01, RL02), em Go puro.
package dominio

import (
	"context"
	"errors"
	"net/mail"
	"regexp"
	"time"
	"unicode/utf8"
	"uuid"
)

// Limites do contrato docs/contratos/openapi/autenticacao.yaml.
const (
	TamanhoMinimoNomeUsuario = 3
	TamanhoMaximoNomeUsuario = 30
	TamanhoMaximoEmail       = 254
	TamanhoMinimoSenha       = 8
	TamanhoMaximoSenha       = 128
)

var caracteresPermitidosNomeUsuario = regexp.MustCompile(`^[a-z0-9._-]+$`)

var (
	ErroNomeUsuarioInvalido  = errors.New("nome de usuario invalido")
	ErroEmailInvalido        = errors.New("e-mail invalido")
	ErroSenhaInvalida        = errors.New("senha invalida")
	ErroNomeUsuarioEmUso     = errors.New("nome de usuario em uso")
	ErroEmailEmUso           = errors.New("e-mail em uso")
	ErroUsuarioNaoEncontrado = errors.New("usuario nao encontrado")
	ErroCredenciaisInvalidas = errors.New("credenciais invalidas")
)

type Usuario struct {
	Identificador uuid.UUID
	NomeUsuario   string
	Email         string
	HashSenha     string
	CriadoEm      time.Time
}

// RepositorioUsuarios guarda os usuarios. Inserir devolve ErroNomeUsuarioEmUso ou
// ErroEmailEmUso quando o cadastro repete um usuario existente; as buscas devolvem
// ErroUsuarioNaoEncontrado quando nao ha usuario, e a por e-mail nao diferencia maiusculas.
type RepositorioUsuarios interface {
	Inserir(contexto context.Context, usuario Usuario) error
	BuscarPorNomeUsuario(contexto context.Context, nomeUsuario string) (Usuario, error)
	BuscarPorEmail(contexto context.Context, email string) (Usuario, error)
}

func ValidarNomeUsuario(nomeUsuario string) error {
	if len(nomeUsuario) < TamanhoMinimoNomeUsuario || len(nomeUsuario) > TamanhoMaximoNomeUsuario {
		return ErroNomeUsuarioInvalido
	}
	if !caracteresPermitidosNomeUsuario.MatchString(nomeUsuario) {
		return ErroNomeUsuarioInvalido
	}
	return nil
}

// ValidarEmail aceita so o endereco puro (maria@exemplo.com), sem nome de exibicao nem espacos.
func ValidarEmail(email string) error {
	if len(email) > TamanhoMaximoEmail {
		return ErroEmailInvalido
	}
	enderecoLido, erro := mail.ParseAddress(email)
	if erro != nil || enderecoLido.Name != "" || enderecoLido.Address != email {
		return ErroEmailInvalido
	}
	return nil
}

// ValidarSenha conta caracteres, nao bytes, e nao exige composicao (NIST SP 800-63B).
func ValidarSenha(senha string) error {
	quantidadeCaracteres := utf8.RuneCountInString(senha)
	if quantidadeCaracteres < TamanhoMinimoSenha || quantidadeCaracteres > TamanhoMaximoSenha {
		return ErroSenhaInvalida
	}
	return nil
}
