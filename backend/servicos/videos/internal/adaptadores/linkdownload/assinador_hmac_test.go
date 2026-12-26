package linkdownload

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
)

var (
	chaveTeste     = []byte("chave-de-teste-com-32-caracteres")
	momentoTeste   = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	expiracaoTeste = momentoTeste.Add(5 * time.Minute)
)

func TestAssinadorHmac(t *testing.T) {
	assinador := NovoAssinadorHmac(chaveTeste)
	identificadorVideo := uuid.NewV7()
	token := assinador.Assinar(identificadorVideo, expiracaoTeste)

	t.Run("deve aceitar o token do video ate o instante anterior a expiracao", func(t *testing.T) {
		if erro := assinador.Verificar(identificadorVideo, token, expiracaoTeste.Add(-time.Second)); erro != nil {
			t.Fatalf("nao esperava erro: %v", erro)
		}
	})

	t.Run("deve gerar um token seguro para a URL", func(t *testing.T) {
		if strings.ContainsAny(token, "+/=?&# ") {
			t.Fatalf("o token tem caracteres que precisariam de escape: %q", token)
		}
	})

	assinaturaAdulterada := func() string {
		expiracao, assinatura, _ := strings.Cut(token, ".")
		trocado := "A"
		if strings.HasPrefix(assinatura, "A") {
			trocado = "B"
		}
		return expiracao + "." + trocado + assinatura[1:]
	}
	expiracaoEstendida := func() string {
		_, assinatura, _ := strings.Cut(token, ".")
		return "9999999999." + assinatura
	}
	casosInvalidos := []struct {
		nome          string
		identificador uuid.UUID
		token         string
		agora         time.Time
	}{
		{"deve recusar o token no instante da expiracao", identificadorVideo, token, expiracaoTeste},
		{"deve recusar o token de outro video", uuid.NewV7(), token, momentoTeste},
		{"deve recusar a assinatura adulterada", identificadorVideo, assinaturaAdulterada(), momentoTeste},
		{"deve recusar a expiracao estendida sem nova assinatura", identificadorVideo, expiracaoEstendida(), momentoTeste},
		{"deve recusar o token sem separador", identificadorVideo, strings.ReplaceAll(token, ".", ""), momentoTeste},
		{"deve recusar a assinatura que nao e base64", identificadorVideo, "123.***", momentoTeste},
		{"deve recusar o token vazio", identificadorVideo, "", momentoTeste},
		{"deve recusar o token assinado com outra chave", identificadorVideo, NovoAssinadorHmac([]byte("outra-chave-com-32-caracteres!!!")).Assinar(identificadorVideo, expiracaoTeste), momentoTeste},
	}
	for _, caso := range casosInvalidos {
		t.Run(caso.nome, func(t *testing.T) {
			if erro := assinador.Verificar(caso.identificador, caso.token, caso.agora); !errors.Is(erro, casosdeuso.ErroLinkInvalido) {
				t.Fatalf("esperava ErroLinkInvalido, recebeu %v", erro)
			}
		})
	}

	t.Run("deve recusar a expiracao que nao e numero mesmo com assinatura valida", func(t *testing.T) {
		expiracao := "nao-e-numero"
		tokenComExpiracaoInvalida := expiracao + "." + codificarAssinatura(assinador, identificadorVideo, expiracao)
		if erro := assinador.Verificar(identificadorVideo, tokenComExpiracaoInvalida, momentoTeste); !errors.Is(erro, casosdeuso.ErroLinkInvalido) {
			t.Fatalf("esperava ErroLinkInvalido, recebeu %v", erro)
		}
	})
}

func codificarAssinatura(assinador *AssinadorHmac, identificadorVideo uuid.UUID, expiracao string) string {
	return base64.RawURLEncoding.EncodeToString(assinador.calcularAssinatura(identificadorVideo, expiracao))
}
