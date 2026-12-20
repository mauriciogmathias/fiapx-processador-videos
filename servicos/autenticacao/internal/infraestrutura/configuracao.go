// Package infraestrutura le a configuracao do servico de autenticacao das variaveis de ambiente.
package infraestrutura

import (
	"crypto/ed25519"
	"fmt"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/bancodedados"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/configuracao"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/tokenacesso"
)

const (
	portaHttpPadrao     = "8080"
	validadeTokenPadrao = 60 * time.Minute
)

type Configuracao struct {
	Banco             bancodedados.Configuracao
	PortaHttp         string
	ValidadeToken     time.Duration
	ChavePrivadaToken ed25519.PrivateKey
}

// LerConfiguracao falha com a lista de todas as variaveis com problema; sem a chave privada o
// servico nao sobe (ADR 0016).
func LerConfiguracao() (Configuracao, error) {
	var leitor configuracao.LeitorVariaveis
	configuracaoLida := Configuracao{
		Banco: bancodedados.Configuracao{
			Endereco:  leitor.LerTextoObrigatorio("ENDERECO_BANCO"),
			NomeBanco: leitor.LerTextoObrigatorio("NOME_BANCO"),
			Usuario:   leitor.LerTextoObrigatorio("USUARIO_BANCO"),
			Senha:     leitor.LerTextoObrigatorio("SENHA_BANCO"),
		},
		PortaHttp:     leitor.LerTextoOuPadrao("PORTA_HTTP", portaHttpPadrao),
		ValidadeToken: leitor.LerDuracaoOuPadrao("VALIDADE_TOKEN", validadeTokenPadrao),
	}
	if chaveCodificada := leitor.LerTextoObrigatorio("CHAVE_PRIVADA_TOKEN"); chaveCodificada != "" {
		chavePrivada, erro := tokenacesso.DecodificarChavePrivada(chaveCodificada)
		if erro != nil {
			leitor.RegistrarErro(fmt.Errorf("a variavel CHAVE_PRIVADA_TOKEN e invalida: %w", erro))
		}
		configuracaoLida.ChavePrivadaToken = chavePrivada
	}
	if erro := leitor.Erro(); erro != nil {
		return Configuracao{}, erro
	}
	return configuracaoLida, nil
}
