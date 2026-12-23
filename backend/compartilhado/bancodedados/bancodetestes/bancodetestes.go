// Package bancodetestes prepara o banco dos testes de integracao: cada teste recebe um schema
// novo, apagado no fim, para os testes nao dependerem uns dos outros nem do que ja existe.
package bancodetestes

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/bancodedados"
)

// VariavelUrlBancoTestes aponta para um PostgreSQL com permissao de criar schemas, como o
// usuario administrador do compose.yaml. Sem ela, os testes de integracao sao pulados.
const VariavelUrlBancoTestes = "URL_BANCO_TESTES"

const tamanhoSufixoSchemaBytes = 6

// AbrirEmSchemaTemporario devolve um pool cujas conexoes usam um schema criado so para o teste.
func AbrirEmSchemaTemporario(t *testing.T) *sql.DB {
	t.Helper()
	urlBanco := os.Getenv(VariavelUrlBancoTestes)
	if urlBanco == "" {
		t.Skipf("defina %s para rodar os testes de integracao", VariavelUrlBancoTestes)
	}
	contexto := context.Background()

	bancoAdministrador, erro := bancodedados.Abrir(contexto, urlBanco)
	if erro != nil {
		t.Fatalf("abrir banco dos testes: %v", erro)
	}
	nomeSchema := gerarNomeSchema(t)
	if _, erro := bancoAdministrador.ExecContext(contexto, "CREATE SCHEMA "+nomeSchema); erro != nil {
		t.Fatalf("criar schema temporario: %v", erro)
	}

	bancoDoTeste, erro := bancodedados.Abrir(contexto, adicionarSearchPath(t, urlBanco, nomeSchema))
	if erro != nil {
		t.Fatalf("abrir banco no schema temporario: %v", erro)
	}
	t.Cleanup(func() {
		if erro := bancoDoTeste.Close(); erro != nil {
			t.Errorf("fechar banco do teste: %v", erro)
		}
		if _, erro := bancoAdministrador.ExecContext(context.Background(), "DROP SCHEMA "+nomeSchema+" CASCADE"); erro != nil {
			t.Errorf("apagar schema temporario: %v", erro)
		}
		if erro := bancoAdministrador.Close(); erro != nil {
			t.Errorf("fechar banco dos testes: %v", erro)
		}
	})
	return bancoDoTeste
}

// gerarNomeSchema so usa hexadecimal: o nome entra no SQL sem parametro, porque DDL nao aceita.
func gerarNomeSchema(t *testing.T) string {
	t.Helper()
	sufixo := make([]byte, tamanhoSufixoSchemaBytes)
	if _, erro := rand.Read(sufixo); erro != nil {
		t.Fatalf("gerar nome do schema: %v", erro)
	}
	return "teste_" + hex.EncodeToString(sufixo)
}

// adicionarSearchPath usa o parametro de sessao search_path, que o pgx repassa ao PostgreSQL.
func adicionarSearchPath(t *testing.T, urlBanco string, nomeSchema string) string {
	t.Helper()
	urlLida, erro := url.Parse(urlBanco)
	if erro != nil {
		t.Fatalf("ler %s: %v", VariavelUrlBancoTestes, erro)
	}
	parametros := urlLida.Query()
	parametros.Set("search_path", nomeSchema)
	urlLida.RawQuery = parametros.Encode()
	return urlLida.String()
}
