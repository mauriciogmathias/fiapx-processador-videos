package infraestrutura

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/tokenacesso"
)

func definirVariaveisValidas(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, chavePrivada, erro := ed25519.GenerateKey(rand.Reader)
	if erro != nil {
		t.Fatalf("gerar chave: %v", erro)
	}
	chaveCodificada, erro := tokenacesso.CodificarChavePrivada(chavePrivada)
	if erro != nil {
		t.Fatalf("codificar chave: %v", erro)
	}
	t.Setenv("ENDERECO_BANCO", "postgres:5432")
	t.Setenv("NOME_BANCO", "fiapx")
	t.Setenv("USUARIO_BANCO", "usuario_autenticacao")
	t.Setenv("SENHA_BANCO", "senha-de-teste")
	t.Setenv("CHAVE_PRIVADA_TOKEN", chaveCodificada)
	t.Setenv("ENDERECO_RABBITMQ", "rabbitmq:5672")
	t.Setenv("USUARIO_RABBITMQ", "fiapx")
	t.Setenv("SENHA_RABBITMQ", "senha-de-teste")
	t.Setenv("ENDERECO_PUBLICO", "http://localhost:8080/")
	t.Setenv("VALIDADE_LINK_SENHA", "")
	t.Setenv("PORTA_HTTP", "")
	t.Setenv("VALIDADE_TOKEN", "")
	return chavePrivada
}

func TestLerConfiguracao(t *testing.T) {
	t.Run("deve ler as variaveis e usar porta 8080, token de 60 minutos e link de senha de 30 por padrao", func(t *testing.T) {
		chavePrivada := definirVariaveisValidas(t)
		configuracaoLida, erro := LerConfiguracao()
		if erro != nil {
			t.Fatalf("ler: %v", erro)
		}
		if configuracaoLida.PortaHttp != "8080" || configuracaoLida.ValidadeToken != 60*time.Minute || configuracaoLida.ValidadeLinkSenha != 30*time.Minute {
			t.Fatalf("padroes inesperados: %+v", configuracaoLida)
		}
		if configuracaoLida.EnderecoPublico != "http://localhost:8080" || configuracaoLida.Mensageria.Endereco != "rabbitmq:5672" {
			t.Fatalf("endereco publico ou fila inesperados: %+v", configuracaoLida)
		}
		if configuracaoLida.Banco.Usuario != "usuario_autenticacao" || !configuracaoLida.ChavePrivadaToken.Equal(chavePrivada) {
			t.Fatal("valores lidos diferentes dos definidos")
		}
	})

	t.Run("deve listar todas as variaveis obrigatorias ausentes de uma vez", func(t *testing.T) {
		definirVariaveisValidas(t)
		t.Setenv("SENHA_BANCO", "")
		t.Setenv("CHAVE_PRIVADA_TOKEN", "")
		_, erro := LerConfiguracao()
		if erro == nil || !strings.Contains(erro.Error(), "SENHA_BANCO") || !strings.Contains(erro.Error(), "CHAVE_PRIVADA_TOKEN") {
			t.Fatalf("esperava as duas variaveis no erro, recebeu %v", erro)
		}
	})

	t.Run("nao deve subir com um endereco publico que nao serve para o link do e-mail", func(t *testing.T) {
		for _, enderecoInvalido := range []string{"localhost:8080", "ftp://fiapx.example", "http://", "/pagina"} {
			definirVariaveisValidas(t)
			t.Setenv("ENDERECO_PUBLICO", enderecoInvalido)
			if _, erro := LerConfiguracao(); erro == nil || !strings.Contains(erro.Error(), "ENDERECO_PUBLICO") {
				t.Errorf("%q: esperava erro do endereco, recebeu %v", enderecoInvalido, erro)
			}
		}
	})

	t.Run("nao deve subir com chave privada invalida", func(t *testing.T) {
		definirVariaveisValidas(t)
		t.Setenv("CHAVE_PRIVADA_TOKEN", "bm90LWEta2V5")
		if _, erro := LerConfiguracao(); erro == nil || !strings.Contains(erro.Error(), "CHAVE_PRIVADA_TOKEN") {
			t.Fatalf("esperava erro da chave, recebeu %v", erro)
		}
	})
}
