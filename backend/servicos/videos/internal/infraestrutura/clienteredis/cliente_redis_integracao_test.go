package clienteredis

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"
)

const variavelEnderecoTestes = "ENDERECO_REDIS_TESTES"

func conectarRedisTestes(t *testing.T, senha string) *Cliente {
	t.Helper()
	endereco := os.Getenv(variavelEnderecoTestes)
	if endereco == "" {
		t.Skipf("defina %s (e a SENHA_REDIS do .env) para rodar os testes de integracao", variavelEnderecoTestes)
	}
	cliente := NovoCliente(Configuracao{Endereco: endereco, Senha: senha, TempoMaximo: time.Second, MaximoConexoes: 2})
	t.Cleanup(func() {
		if erro := cliente.Fechar(); erro != nil {
			t.Errorf("fechar cliente: %v", erro)
		}
	})
	return cliente
}

func gerarChaveTeste(t *testing.T) string {
	t.Helper()
	sufixo := make([]byte, 6)
	if _, erro := rand.Read(sufixo); erro != nil {
		t.Fatalf("gerar sufixo: %v", erro)
	}
	return "testes:" + hex.EncodeToString(sufixo)
}

func TestClienteRedisIntegracao(t *testing.T) {
	cliente := conectarRedisTestes(t, os.Getenv("SENHA_REDIS"))
	contexto := context.Background()

	t.Run("deve gravar e ler um valor binario com validade", func(t *testing.T) {
		chave := gerarChaveTeste(t)
		valor := []byte("{\"videos\":[]}\r\n\x00fim")
		if erro := cliente.Gravar(contexto, chave, valor, time.Minute); erro != nil {
			t.Fatalf("gravar: %v", erro)
		}
		lido, encontrado, erro := cliente.Ler(contexto, chave)
		if erro != nil || !encontrado || string(lido) != string(valor) {
			t.Fatalf("lido=%q encontrado=%v erro=%v", lido, encontrado, erro)
		}
	})

	t.Run("deve informar a chave inexistente", func(t *testing.T) {
		if _, encontrado, erro := cliente.Ler(contexto, gerarChaveTeste(t)); erro != nil || encontrado {
			t.Fatalf("encontrado=%v erro=%v", encontrado, erro)
		}
	})

	t.Run("deve incrementar o numero da chave mantendo a validade", func(t *testing.T) {
		chave := gerarChaveTeste(t)
		// A validade faz a chave do teste sumir sozinha; o INCR a preserva.
		if erro := cliente.Gravar(contexto, chave, []byte("0"), time.Minute); erro != nil {
			t.Fatalf("gravar: %v", erro)
		}
		for esperado := int64(1); esperado <= 2; esperado++ {
			if valor, erro := cliente.Incrementar(contexto, chave); erro != nil || valor != esperado {
				t.Fatalf("esperava %d, recebeu %d (erro %v)", esperado, valor, erro)
			}
		}
		if lido, _, erro := cliente.Ler(contexto, chave); erro != nil || string(lido) != "2" {
			t.Fatalf("lido=%q erro=%v", lido, erro)
		}
	})

	t.Run("deve expirar o valor no fim da validade", func(t *testing.T) {
		chave := gerarChaveTeste(t)
		if erro := cliente.Gravar(contexto, chave, []byte("valor"), time.Second); erro != nil {
			t.Fatalf("gravar: %v", erro)
		}
		time.Sleep(1500 * time.Millisecond)
		if _, encontrado, erro := cliente.Ler(contexto, chave); erro != nil || encontrado {
			t.Fatalf("o valor devia ter expirado: encontrado=%v erro=%v", encontrado, erro)
		}
	})

	t.Run("deve recusar a senha errada", func(t *testing.T) {
		clienteSenhaErrada := conectarRedisTestes(t, "senha-errada")
		if _, _, erro := clienteSenhaErrada.Ler(contexto, gerarChaveTeste(t)); erro == nil || !strings.Contains(erro.Error(), "autenticar") {
			t.Fatalf("esperava a falha de autenticacao, recebeu %v", erro)
		}
	})
}
