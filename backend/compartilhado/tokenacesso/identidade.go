// Package tokenacesso emite e valida o token de acesso (JWT assinado com Ed25519) descrito
// no README.md, na RFC-001 e no ADR-006. O JWT e escrito a mao, com a
// biblioteca padrao, para aceitar somente o algoritmo Ed25519.
package tokenacesso

import (
	"errors"
	"uuid"
)

const (
	algoritmoAssinatura    = "Ed25519"
	tipoToken              = "JWT"
	IdentificadorEmissor   = "fiapx-autenticacao"
	IdentificadorAudiencia = "fiapx"
)

// ErroTokenInvalido e devolvido para qualquer token recusado; o motivo vem no texto do erro,
// para os logs, mas quem chama so precisa saber que o token nao vale.
var ErroTokenInvalido = errors.New("token de acesso invalido")

// Identidade e o usuario representado pelo token.
type Identidade struct {
	IdentificadorUsuario uuid.UUID
	NomeUsuario          string
	Email                string
}

type cabecalhoToken struct {
	Algoritmo string `json:"alg"`
	Tipo      string `json:"typ"`
}

type reivindicacoesToken struct {
	Emissor     string `json:"iss"`
	Audiencia   string `json:"aud"`
	Sujeito     string `json:"sub"`
	NomeUsuario string `json:"nomeUsuario"`
	Email       string `json:"email"`
	EmitidoEm   int64  `json:"iat"`
	ExpiraEm    int64  `json:"exp"`
}
