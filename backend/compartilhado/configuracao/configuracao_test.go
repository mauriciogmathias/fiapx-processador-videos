package configuracao

import (
	"strings"
	"testing"
	"time"
)

func TestLeitorVariaveis(t *testing.T) {
	t.Run("deve juntar no mesmo erro todas as variaveis obrigatorias ausentes", func(t *testing.T) {
		t.Setenv("VARIAVEL_AUSENTE_UM", "")
		t.Setenv("VARIAVEL_AUSENTE_DOIS", "")
		var leitor LeitorVariaveis
		leitor.LerTextoObrigatorio("VARIAVEL_AUSENTE_UM")
		leitor.LerTextoObrigatorio("VARIAVEL_AUSENTE_DOIS")
		erro := leitor.Erro()
		if erro == nil || !strings.Contains(erro.Error(), "VARIAVEL_AUSENTE_UM") || !strings.Contains(erro.Error(), "VARIAVEL_AUSENTE_DOIS") {
			t.Fatalf("esperava as duas variaveis no erro, recebeu %v", erro)
		}
	})

	t.Run("deve usar o valor padrao quando a variavel opcional nao existe", func(t *testing.T) {
		t.Setenv("PORTA_TESTE", "")
		var leitor LeitorVariaveis
		if porta := leitor.LerTextoOuPadrao("PORTA_TESTE", "8080"); porta != "8080" {
			t.Fatalf("esperava 8080, recebeu %s", porta)
		}
	})

	t.Run("deve ler uma duracao no formato do Go", func(t *testing.T) {
		t.Setenv("VALIDADE_TESTE", "90m")
		var leitor LeitorVariaveis
		if duracao := leitor.LerDuracaoOuPadrao("VALIDADE_TESTE", time.Hour); duracao != 90*time.Minute {
			t.Fatalf("esperava 90m, recebeu %v", duracao)
		}
		if erro := leitor.Erro(); erro != nil {
			t.Fatalf("nao esperava erro: %v", erro)
		}
	})

	t.Run("deve recusar duracao invalida ou nao positiva", func(t *testing.T) {
		for _, valorInvalido := range []string{"sessenta minutos", "0s", "-5m"} {
			t.Setenv("VALIDADE_TESTE", valorInvalido)
			var leitor LeitorVariaveis
			leitor.LerDuracaoOuPadrao("VALIDADE_TESTE", time.Hour)
			if leitor.Erro() == nil {
				t.Fatalf("esperava erro para %q", valorInvalido)
			}
		}
	})

	t.Run("deve ler um inteiro positivo ou usar o padrao", func(t *testing.T) {
		t.Setenv("LIMITE_TESTE", "524288000")
		t.Setenv("LIMITE_AUSENTE", "")
		var leitor LeitorVariaveis
		if limite := leitor.LerInteiroPositivoOuPadrao("LIMITE_TESTE", 1); limite != 524288000 {
			t.Fatalf("esperava 524288000, recebeu %d", limite)
		}
		if limite := leitor.LerInteiroPositivoOuPadrao("LIMITE_AUSENTE", 7); limite != 7 {
			t.Fatalf("esperava o padrao 7, recebeu %d", limite)
		}
		if erro := leitor.Erro(); erro != nil {
			t.Fatalf("nao esperava erro: %v", erro)
		}
	})

	t.Run("deve recusar inteiro invalido ou nao positivo", func(t *testing.T) {
		for _, valorInvalido := range []string{"quinhentos", "0", "-3", "1.5"} {
			t.Setenv("LIMITE_TESTE", valorInvalido)
			var leitor LeitorVariaveis
			leitor.LerInteiroPositivoOuPadrao("LIMITE_TESTE", 1)
			if leitor.Erro() == nil {
				t.Fatalf("esperava erro para %q", valorInvalido)
			}
		}
	})

	t.Run("deve ler um endereco http sem a barra final", func(t *testing.T) {
		t.Setenv("ENDERECO_TESTE", "https://fiapx.example/")
		var leitor LeitorVariaveis
		if endereco := leitor.LerEnderecoHttpObrigatorio("ENDERECO_TESTE"); endereco != "https://fiapx.example" || leitor.Erro() != nil {
			t.Fatalf("endereco=%q erro=%v", endereco, leitor.Erro())
		}
	})

	t.Run("deve recusar um endereco ausente ou que nao serve para um link", func(t *testing.T) {
		for _, enderecoInvalido := range []string{"", "localhost:8080", "ftp://fiapx.example", "http://", "/pagina"} {
			t.Setenv("ENDERECO_TESTE", enderecoInvalido)
			var leitor LeitorVariaveis
			leitor.LerEnderecoHttpObrigatorio("ENDERECO_TESTE")
			if erro := leitor.Erro(); erro == nil || !strings.Contains(erro.Error(), "ENDERECO_TESTE") {
				t.Errorf("%q: esperava erro do endereco, recebeu %v", enderecoInvalido, erro)
			}
		}
	})
}

func TestLerEnderecoHttpOpcional(t *testing.T) {
	t.Run("deve devolver vazio, sem erro, para a variavel ausente", func(t *testing.T) {
		t.Setenv("ENDERECO_TESTE", "")
		var leitor LeitorVariaveis
		if endereco := leitor.LerEnderecoHttpOpcional("ENDERECO_TESTE"); endereco != "" || leitor.Erro() != nil {
			t.Fatalf("endereco=%q erro=%v", endereco, leitor.Erro())
		}
	})
	t.Run("deve recusar um endereco invalido", func(t *testing.T) {
		t.Setenv("ENDERECO_TESTE", "jaeger:4318")
		var leitor LeitorVariaveis
		leitor.LerEnderecoHttpOpcional("ENDERECO_TESTE")
		if erro := leitor.Erro(); erro == nil || !strings.Contains(erro.Error(), "ENDERECO_TESTE") {
			t.Fatalf("esperava erro do endereco, recebeu %v", erro)
		}
	})
}
