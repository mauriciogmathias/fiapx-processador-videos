package dominio

import (
	"errors"
	"strings"
	"testing"
)

func TestValidarNomeUsuario(t *testing.T) {
	nomesValidos := []string{"ana", "maria.silva", "joao_123", "user-name", strings.Repeat("a", TamanhoMaximoNomeUsuario)}
	for _, nomeValido := range nomesValidos {
		t.Run("deve aceitar o nome "+nomeValido, func(t *testing.T) {
			if erro := ValidarNomeUsuario(nomeValido); erro != nil {
				t.Fatalf("esperava aceitar, recebeu %v", erro)
			}
		})
	}

	casosInvalidos := []struct {
		descricao   string
		nomeUsuario string
	}{
		{"deve recusar nome com menos de 3 caracteres", "ab"},
		{"deve recusar nome com mais de 30 caracteres", strings.Repeat("a", TamanhoMaximoNomeUsuario+1)},
		{"deve recusar nome com letra maiuscula", "Maria"},
		{"deve recusar nome com espaco", "maria silva"},
		{"deve recusar nome com acento", "joão"},
		{"deve recusar nome vazio", ""},
	}
	for _, caso := range casosInvalidos {
		t.Run(caso.descricao, func(t *testing.T) {
			if erro := ValidarNomeUsuario(caso.nomeUsuario); !errors.Is(erro, ErroNomeUsuarioInvalido) {
				t.Fatalf("esperava ErroNomeUsuarioInvalido, recebeu %v", erro)
			}
		})
	}
}

func TestValidarEmail(t *testing.T) {
	t.Run("deve aceitar um endereco simples", func(t *testing.T) {
		if erro := ValidarEmail("maria@exemplo.com"); erro != nil {
			t.Fatalf("esperava aceitar, recebeu %v", erro)
		}
	})

	t.Run("deve aceitar endereco com letras maiusculas", func(t *testing.T) {
		if erro := ValidarEmail("Maria.Silva@Exemplo.com"); erro != nil {
			t.Fatalf("esperava aceitar, recebeu %v", erro)
		}
	})

	casosInvalidos := []struct {
		descricao string
		email     string
	}{
		{"deve recusar texto sem arroba", "maria.exemplo.com"},
		{"deve recusar endereco com nome de exibicao", "Maria <maria@exemplo.com>"},
		{"deve recusar endereco com espaco nas pontas", " maria@exemplo.com "},
		{"deve recusar endereco vazio", ""},
		{"deve recusar endereco com mais de 254 caracteres", strings.Repeat("a", 64) + "@" + strings.Repeat("b", 186) + ".com"},
	}
	for _, caso := range casosInvalidos {
		t.Run(caso.descricao, func(t *testing.T) {
			if erro := ValidarEmail(caso.email); !errors.Is(erro, ErroEmailInvalido) {
				t.Fatalf("esperava ErroEmailInvalido, recebeu %v", erro)
			}
		})
	}
}

func TestValidarSenha(t *testing.T) {
	t.Run("deve aceitar frase longa sem regra de composicao", func(t *testing.T) {
		if erro := ValidarSenha("uma frase longa e facil de lembrar"); erro != nil {
			t.Fatalf("esperava aceitar, recebeu %v", erro)
		}
	})

	t.Run("deve contar caracteres acentuados como um caractere cada", func(t *testing.T) {
		senhaCom128Caracteres := strings.Repeat("ç", TamanhoMaximoSenha)
		if erro := ValidarSenha(senhaCom128Caracteres); erro != nil {
			t.Fatalf("esperava aceitar 128 caracteres de 2 bytes, recebeu %v", erro)
		}
	})

	t.Run("deve recusar senha com menos de 8 caracteres", func(t *testing.T) {
		if erro := ValidarSenha("1234567"); !errors.Is(erro, ErroSenhaInvalida) {
			t.Fatalf("esperava ErroSenhaInvalida, recebeu %v", erro)
		}
	})

	t.Run("deve recusar senha com mais de 128 caracteres", func(t *testing.T) {
		if erro := ValidarSenha(strings.Repeat("a", TamanhoMaximoSenha+1)); !errors.Is(erro, ErroSenhaInvalida) {
			t.Fatalf("esperava ErroSenhaInvalida, recebeu %v", erro)
		}
	})
}
