package hashsenha

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

// Poucas iteracoes deixam os testes rapidos; o formato e a verificacao nao mudam.
const iteracoesTeste = 1_000

func TestGerarHash(t *testing.T) {
	servicoSenhas := NovoServicoSenhasPbkdf2(iteracoesTeste)

	t.Run("deve gravar algoritmo, iteracoes, salt de 16 bytes e hash de 32 bytes", func(t *testing.T) {
		hashSenha, erro := servicoSenhas.GerarHash("uma frase longa")
		if erro != nil {
			t.Fatalf("gerar hash: %v", erro)
		}
		partes := strings.Split(hashSenha, "$")
		if len(partes) != 4 || partes[0] != "pbkdf2-sha256" || partes[1] != "1000" {
			t.Fatalf("formato inesperado: %s", hashSenha)
		}
		salt, erroSalt := codificacaoBase64.DecodeString(partes[2])
		hashCalculado, erroHash := codificacaoBase64.DecodeString(partes[3])
		if erroSalt != nil || erroHash != nil || len(salt) != 16 || len(hashCalculado) != 32 {
			t.Fatalf("salt ou hash com tamanho inesperado: %s", hashSenha)
		}
	})

	t.Run("deve gerar hashes diferentes para a mesma senha por causa do salt", func(t *testing.T) {
		primeiroHash, erro := servicoSenhas.GerarHash("uma frase longa")
		if erro != nil {
			t.Fatalf("gerar hash: %v", erro)
		}
		segundoHash, erro := servicoSenhas.GerarHash("uma frase longa")
		if erro != nil {
			t.Fatalf("gerar hash: %v", erro)
		}
		if primeiroHash == segundoHash {
			t.Fatal("os hashes deveriam ser diferentes")
		}
	})

	t.Run("deve usar 600000 iteracoes como recomendacao de producao", func(t *testing.T) {
		if IteracoesRecomendadas != 600_000 {
			t.Fatalf("iteracoes recomendadas mudaram: %d", IteracoesRecomendadas)
		}
	})
}

func TestVerificarSenha(t *testing.T) {
	servicoSenhas := NovoServicoSenhasPbkdf2(iteracoesTeste)
	hashSenha, erro := servicoSenhas.GerarHash("uma frase longa")
	if erro != nil {
		t.Fatalf("gerar hash: %v", erro)
	}

	t.Run("deve confirmar a senha correta", func(t *testing.T) {
		senhaConfere, erro := servicoSenhas.VerificarSenha("uma frase longa", hashSenha)
		if erro != nil || !senhaConfere {
			t.Fatalf("esperava confirmar, recebeu %v e %v", senhaConfere, erro)
		}
	})

	t.Run("deve recusar a senha errada sem erro", func(t *testing.T) {
		senhaConfere, erro := servicoSenhas.VerificarSenha("uma frase longa!", hashSenha)
		if erro != nil || senhaConfere {
			t.Fatalf("esperava recusar, recebeu %v e %v", senhaConfere, erro)
		}
	})

	t.Run("deve usar as iteracoes gravadas no hash e nao as do servico", func(t *testing.T) {
		servicoComOutrasIteracoes := NovoServicoSenhasPbkdf2(iteracoesTeste * 2)
		senhaConfere, erro := servicoComOutrasIteracoes.VerificarSenha("uma frase longa", hashSenha)
		if erro != nil || !senhaConfere {
			t.Fatalf("esperava confirmar, recebeu %v e %v", senhaConfere, erro)
		}
	})

	t.Run("deve conferir um hash montado de forma independente com a biblioteca padrao", func(t *testing.T) {
		salt, erro := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
		if erro != nil {
			t.Fatalf("decodificar salt: %v", erro)
		}
		hashCalculado, erro := pbkdf2.Key(sha256.New, "senha conhecida", salt, iteracoesTeste, 32)
		if erro != nil {
			t.Fatalf("calcular: %v", erro)
		}
		hashMontado := "pbkdf2-sha256$1000$" + codificacaoBase64.EncodeToString(salt) + "$" + codificacaoBase64.EncodeToString(hashCalculado)
		senhaConfere, erro := servicoSenhas.VerificarSenha("senha conhecida", hashMontado)
		if erro != nil || !senhaConfere {
			t.Fatalf("esperava confirmar, recebeu %v e %v", senhaConfere, erro)
		}
	})

	hashesMalformados := []struct {
		descricao string
		hashSenha string
	}{
		{"deve recusar hash vazio", ""},
		{"deve recusar outro algoritmo", strings.Replace(hashSenha, "pbkdf2-sha256", "bcrypt", 1)},
		{"deve recusar iteracoes que nao sao numero", strings.Replace(hashSenha, "$1000$", "$mil$", 1)},
		{"deve recusar iteracoes zeradas", strings.Replace(hashSenha, "$1000$", "$0$", 1)},
		{"deve recusar hash com partes faltando", strings.Join(strings.Split(hashSenha, "$")[:3], "$")},
		{"deve recusar salt fora de base64", "pbkdf2-sha256$1000$***$" + strings.Split(hashSenha, "$")[3]},
	}
	for _, caso := range hashesMalformados {
		t.Run(caso.descricao, func(t *testing.T) {
			if _, erro := servicoSenhas.VerificarSenha("uma frase longa", caso.hashSenha); !errors.Is(erro, ErroHashMalformado) {
				t.Fatalf("esperava ErroHashMalformado, recebeu %v", erro)
			}
		})
	}
}
