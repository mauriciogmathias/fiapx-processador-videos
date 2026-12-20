package infraestrutura

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/tokenacesso"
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
	t.Setenv("PORTA_HTTP", "")
	t.Setenv("VALIDADE_TOKEN", "")
	return chavePrivada
}

func TestLerConfiguracao(t *testing.T) {
	t.Run("deve ler as variaveis e usar porta 8080 e validade de 60 minutos por padrao", func(t *testing.T) {
		chavePrivada := definirVariaveisValidas(t)
		configuracaoLida, erro := LerConfiguracao()
		if erro != nil {
			t.Fatalf("ler: %v", erro)
		}
		if configuracaoLida.PortaHttp != "8080" || configuracaoLida.ValidadeToken != 60*time.Minute {
			t.Fatalf("padroes inesperados: %+v", configuracaoLida)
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

	t.Run("nao deve subir com chave privada invalida", func(t *testing.T) {
		definirVariaveisValidas(t)
		t.Setenv("CHAVE_PRIVADA_TOKEN", "bm90LWEta2V5")
		if _, erro := LerConfiguracao(); erro == nil || !strings.Contains(erro.Error(), "CHAVE_PRIVADA_TOKEN") {
			t.Fatalf("esperava erro da chave, recebeu %v", erro)
		}
	})
}
