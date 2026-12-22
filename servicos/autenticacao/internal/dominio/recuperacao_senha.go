package dominio

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
	"uuid"
)

// ErroLinkSenhaInvalido cobre o link que nunca existiu, o vencido, o ja usado e o substituido por
// outro pedido: quem usa so precisa saber que deve pedir outro.
var ErroLinkSenhaInvalido = errors.New("link de senha nova invalido")

// RecuperacaoSenha e o pedido em aberto de um usuario que esqueceu a senha (RL20). O codigo do
// link nunca e guardado, so o hash dele.
type RecuperacaoSenha struct {
	IdentificadorUsuario uuid.UUID
	HashCodigo           string
	CriadaEm             time.Time
	ExpiraEm             time.Time
}

// RepositorioRecuperacoesSenha guarda no maximo um pedido por usuario. RedefinirSenha troca a
// senha e apaga o pedido numa unica operacao, para o link valer uma vez so; devolve
// ErroLinkSenhaInvalido quando nao ha pedido com o hash ou quando ele venceu.
type RepositorioRecuperacoesSenha interface {
	Salvar(contexto context.Context, recuperacao RecuperacaoSenha) error
	RedefinirSenha(contexto context.Context, hashCodigo string, novoHashSenha string, agora time.Time) error
}

// NovaRecuperacaoSenha devolve tambem o codigo, que so pode ir para o link do e-mail.
func NovaRecuperacaoSenha(identificadorUsuario uuid.UUID, validade time.Duration, agora time.Time) (recuperacao RecuperacaoSenha, codigo string) {
	codigo = rand.Text()
	return RecuperacaoSenha{
		IdentificadorUsuario: identificadorUsuario,
		HashCodigo:           CalcularHashCodigo(codigo),
		CriadaEm:             agora,
		ExpiraEm:             agora.Add(validade),
	}, codigo
}

// CalcularHashCodigo usa SHA-256 simples, e nao PBKDF2 como na senha: o codigo e aleatorio, com
// pelo menos 128 bits, e nao da para adivinhar por tentativa.
func CalcularHashCodigo(codigo string) string {
	hashCodigo := sha256.Sum256([]byte(codigo))
	return hex.EncodeToString(hashCodigo[:])
}
