package infraestrutura

import (
	"crypto/ed25519"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/tokenacesso"
)

var variaveisOpcionais = []string{
	"BUCKET_ARMAZENAMENTO", "PORTA_HTTP", "TAMANHO_MAXIMO_VIDEO_BYTES", "MAXIMO_ENVIOS_SIMULTANEOS", "PRAZO_RETENCAO",
	"INTERVALO_PUBLICACAO_OUTBOX", "TAMANHO_LOTE_OUTBOX", "CREDITOS_CONSUMO",
}

func definirVariaveisValidas(t *testing.T) ed25519.PublicKey {
	t.Helper()
	chavePublica, _, erro := ed25519.GenerateKey(rand.Reader)
	if erro != nil {
		t.Fatalf("gerar chave: %v", erro)
	}
	chaveCodificada, erro := tokenacesso.CodificarChavePublica(chavePublica)
	if erro != nil {
		t.Fatalf("codificar chave: %v", erro)
	}
	obrigatorias := map[string]string{
		"ENDERECO_BANCO": "postgres:5432", "NOME_BANCO": "fiapx", "USUARIO_BANCO": "usuario_videos", "SENHA_BANCO": "senha-de-teste",
		"ENDERECO_RABBITMQ": "rabbitmq:5672", "USUARIO_RABBITMQ": "fiapx", "SENHA_RABBITMQ": "senha-de-teste",
		"ENDERECO_ARMAZENAMENTO": "seaweedfs:8333", "CHAVE_ACESSO_ARMAZENAMENTO": "acesso", "CHAVE_SECRETA_ARMAZENAMENTO": "secreta",
		"CHAVE_PUBLICA_TOKEN": chaveCodificada,
	}
	for nome, valor := range obrigatorias {
		t.Setenv(nome, valor)
	}
	for _, nome := range variaveisOpcionais {
		t.Setenv(nome, "")
	}
	return chavePublica
}

func TestLerConfiguracao(t *testing.T) {
	t.Run("deve ler as variaveis e usar os padroes de 500 MB, 4 envios, 7 dias, outbox a cada 1 s e o bucket fiapx-arquivos", func(t *testing.T) {
		chavePublica := definirVariaveisValidas(t)
		configuracaoLida, erro := LerConfiguracao()
		if erro != nil {
			t.Fatalf("ler: %v", erro)
		}
		if configuracaoLida.TamanhoMaximoVideoBytes != 500<<20 || configuracaoLida.MaximoEnviosSimultaneos != 4 ||
			configuracaoLida.PrazoRetencao != 7*24*time.Hour || configuracaoLida.IntervaloPublicacaoOutbox != time.Second ||
			configuracaoLida.TamanhoLoteOutbox != 100 || configuracaoLida.CreditosConsumo != 10 ||
			configuracaoLida.Armazenamento.Bucket != "fiapx-arquivos" || configuracaoLida.PortaHttp != "8080" {
			t.Fatalf("padroes inesperados: %+v", configuracaoLida)
		}
		if configuracaoLida.Banco.Usuario != "usuario_videos" || configuracaoLida.Mensageria.Endereco != "rabbitmq:5672" ||
			configuracaoLida.Armazenamento.ChaveSecreta != "secreta" || !configuracaoLida.ChavePublicaToken.Equal(chavePublica) {
			t.Fatal("valores lidos diferentes dos definidos")
		}
	})

	t.Run("deve aceitar os valores opcionais definidos", func(t *testing.T) {
		definirVariaveisValidas(t)
		t.Setenv("MAXIMO_ENVIOS_SIMULTANEOS", "2")
		t.Setenv("PRAZO_RETENCAO", "1h")
		configuracaoLida, erro := LerConfiguracao()
		if erro != nil || configuracaoLida.MaximoEnviosSimultaneos != 2 || configuracaoLida.PrazoRetencao != time.Hour {
			t.Fatalf("erro=%v configuracao=%+v", erro, configuracaoLida)
		}
	})

	t.Run("deve listar todas as variaveis com problema de uma vez", func(t *testing.T) {
		definirVariaveisValidas(t)
		t.Setenv("SENHA_RABBITMQ", "")
		t.Setenv("CHAVE_SECRETA_ARMAZENAMENTO", "")
		t.Setenv("MAXIMO_ENVIOS_SIMULTANEOS", "0")
		_, erro := LerConfiguracao()
		for _, nome := range []string{"SENHA_RABBITMQ", "CHAVE_SECRETA_ARMAZENAMENTO", "MAXIMO_ENVIOS_SIMULTANEOS"} {
			if erro == nil || !strings.Contains(erro.Error(), nome) {
				t.Fatalf("esperava %s no erro, recebeu %v", nome, erro)
			}
		}
	})

	t.Run("nao deve subir com chave publica invalida", func(t *testing.T) {
		definirVariaveisValidas(t)
		t.Setenv("CHAVE_PUBLICA_TOKEN", "bm90LWEta2V5")
		if _, erro := LerConfiguracao(); erro == nil || !strings.Contains(erro.Error(), "CHAVE_PUBLICA_TOKEN") {
			t.Fatalf("esperava erro da chave, recebeu %v", erro)
		}
	})
}
