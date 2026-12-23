package infraestrutura

import (
	"os"
	"strings"
	"testing"
	"time"
)

func definirVariaveisValidas(t *testing.T) {
	t.Helper()
	variaveis := map[string]string{
		"ENDERECO_RABBITMQ": "rabbitmq:5672", "USUARIO_RABBITMQ": "fiapx", "SENHA_RABBITMQ": "senha-de-teste",
		"ENDERECO_ARMAZENAMENTO": "seaweedfs:8333", "CHAVE_ACESSO_ARMAZENAMENTO": "acesso", "CHAVE_SECRETA_ARMAZENAMENTO": "secreta",
		"BUCKET_ARMAZENAMENTO": "", "DURACAO_MAXIMA_VIDEO": "", "TEMPO_MAXIMO_FFMPEG": "", "PASTA_TRABALHO": "", "PORTA_HTTP": "",
	}
	for nome, valor := range variaveis {
		t.Setenv(nome, valor)
	}
}

func TestLerConfiguracao(t *testing.T) {
	t.Run("deve usar os padroes de 10 min de video, 3 min de ffmpeg e a pasta temporaria do sistema", func(t *testing.T) {
		definirVariaveisValidas(t)
		configuracaoLida, erro := LerConfiguracao()
		if erro != nil {
			t.Fatal(erro)
		}
		if configuracaoLida.DuracaoMaximaVideo != 10*time.Minute || configuracaoLida.TempoMaximoFfmpeg != 3*time.Minute ||
			configuracaoLida.PastaTrabalho != os.TempDir() || configuracaoLida.Armazenamento.Bucket != "fiapx-arquivos" || configuracaoLida.PortaHttp != "8080" {
			t.Fatalf("padroes inesperados: %+v", configuracaoLida)
		}
		if configuracaoLida.Mensageria.Endereco != "rabbitmq:5672" || configuracaoLida.Armazenamento.ChaveSecreta != "secreta" {
			t.Fatal("valores lidos diferentes dos definidos")
		}
	})

	t.Run("deve aceitar os valores opcionais definidos", func(t *testing.T) {
		definirVariaveisValidas(t)
		t.Setenv("DURACAO_MAXIMA_VIDEO", "5m")
		t.Setenv("TEMPO_MAXIMO_FFMPEG", "90s")
		t.Setenv("PASTA_TRABALHO", "/dados")
		configuracaoLida, erro := LerConfiguracao()
		if erro != nil || configuracaoLida.DuracaoMaximaVideo != 5*time.Minute || configuracaoLida.TempoMaximoFfmpeg != 90*time.Second || configuracaoLida.PastaTrabalho != "/dados" {
			t.Fatalf("erro=%v configuracao=%+v", erro, configuracaoLida)
		}
	})

	t.Run("deve listar juntas todas as variaveis com problema", func(t *testing.T) {
		definirVariaveisValidas(t)
		t.Setenv("ENDERECO_RABBITMQ", "")
		t.Setenv("CHAVE_SECRETA_ARMAZENAMENTO", "")
		t.Setenv("TEMPO_MAXIMO_FFMPEG", "tres minutos")
		_, erro := LerConfiguracao()
		if erro == nil {
			t.Fatal("esperava erro")
		}
		for _, nome := range []string{"ENDERECO_RABBITMQ", "CHAVE_SECRETA_ARMAZENAMENTO", "TEMPO_MAXIMO_FFMPEG"} {
			if !strings.Contains(erro.Error(), nome) {
				t.Errorf("o erro devia citar %s: %v", nome, erro)
			}
		}
	})
}
