// Comando gerarchavestoken gera um par de chaves Ed25519 para o token de acesso e imprime as
// duas linhas do .env. E usado por infra/criar_arquivo_env.sh; foi escrito em Go porque o
// LibreSSL que vem no macOS nao gera chaves Ed25519.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"os"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/tokenacesso"
)

func main() {
	if erro := imprimirParDeChaves(); erro != nil {
		fmt.Fprintln(os.Stderr, "gerar chaves do token:", erro)
		os.Exit(1)
	}
}

func imprimirParDeChaves() error {
	chavePublica, chavePrivada, erro := ed25519.GenerateKey(rand.Reader)
	if erro != nil {
		return fmt.Errorf("gerar par Ed25519: %w", erro)
	}
	chavePrivadaCodificada, erro := tokenacesso.CodificarChavePrivada(chavePrivada)
	if erro != nil {
		return erro
	}
	chavePublicaCodificada, erro := tokenacesso.CodificarChavePublica(chavePublica)
	if erro != nil {
		return erro
	}
	fmt.Printf("CHAVE_PRIVADA_TOKEN=%s\nCHAVE_PUBLICA_TOKEN=%s\n", chavePrivadaCodificada, chavePublicaCodificada)
	return nil
}
