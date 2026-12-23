package tokenacesso

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"
)

var momentoEmissao = time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)

const validadeTeste = 60 * time.Minute

func gerarParDeChaves(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	chavePublica, chavePrivada, erro := ed25519.GenerateKey(rand.Reader)
	if erro != nil {
		t.Fatalf("gerar par de chaves: %v", erro)
	}
	return chavePublica, chavePrivada
}

func relogioFixo(momento time.Time) func() time.Time {
	return func() time.Time { return momento }
}

func identidadeTeste() Identidade {
	return Identidade{
		IdentificadorUsuario: uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30"),
		NomeUsuario:          "maria.silva",
		Email:                "maria@exemplo.com",
	}
}

func reivindicacoesValidas() reivindicacoesToken {
	return reivindicacoesToken{
		Emissor:     IdentificadorEmissor,
		Audiencia:   IdentificadorAudiencia,
		Sujeito:     identidadeTeste().IdentificadorUsuario.String(),
		NomeUsuario: identidadeTeste().NomeUsuario,
		Email:       identidadeTeste().Email,
		EmitidoEm:   momentoEmissao.Unix(),
		ExpiraEm:    momentoEmissao.Add(validadeTeste).Unix(),
	}
}

func montarTokenAssinado(t *testing.T, chavePrivada ed25519.PrivateKey, cabecalho any, reivindicacoes any) string {
	t.Helper()
	cabecalhoCodificado, erro := codificarParteJson(cabecalho)
	if erro != nil {
		t.Fatalf("codificar cabecalho: %v", erro)
	}
	reivindicacoesCodificadas, erro := codificarParteJson(reivindicacoes)
	if erro != nil {
		t.Fatalf("codificar reivindicacoes: %v", erro)
	}
	conteudoAssinado := cabecalhoCodificado + "." + reivindicacoesCodificadas
	assinatura := ed25519.Sign(chavePrivada, []byte(conteudoAssinado))
	return conteudoAssinado + "." + base64.RawURLEncoding.EncodeToString(assinatura)
}

func verificarTokenRecusado(t *testing.T, validador *Validador, token string) {
	t.Helper()
	_, erro := validador.Validar(token)
	if !errors.Is(erro, ErroTokenInvalido) {
		t.Fatalf("esperava ErroTokenInvalido, recebeu %v", erro)
	}
}

func TestEmitirEValidarToken(t *testing.T) {
	chavePublica, chavePrivada := gerarParDeChaves(t)
	emissor := NovoEmissor(chavePrivada, validadeTeste, relogioFixo(momentoEmissao))
	validador := NovoValidador(chavePublica, relogioFixo(momentoEmissao.Add(time.Minute)))

	t.Run("deve devolver a mesma identidade que foi usada na emissao", func(t *testing.T) {
		tokenEmitido, erro := emissor.Emitir(identidadeTeste())
		if erro != nil {
			t.Fatalf("emitir: %v", erro)
		}
		identidade, erro := validador.Validar(tokenEmitido.Token)
		if erro != nil {
			t.Fatalf("validar: %v", erro)
		}
		if identidade != identidadeTeste() {
			t.Fatalf("identidade diferente: %+v", identidade)
		}
	})

	t.Run("deve expirar 60 minutos depois da emissao", func(t *testing.T) {
		tokenEmitido, erro := emissor.Emitir(identidadeTeste())
		if erro != nil {
			t.Fatalf("emitir: %v", erro)
		}
		if !tokenEmitido.ExpiraEm.Equal(momentoEmissao.Add(validadeTeste)) {
			t.Fatalf("expiracao inesperada: %v", tokenEmitido.ExpiraEm)
		}
	})

	t.Run("deve usar o cabecalho com alg Ed25519 e typ JWT do contrato", func(t *testing.T) {
		tokenEmitido, erro := emissor.Emitir(identidadeTeste())
		if erro != nil {
			t.Fatalf("emitir: %v", erro)
		}
		cabecalhoJson, erro := base64.RawURLEncoding.DecodeString(strings.Split(tokenEmitido.Token, ".")[0])
		if erro != nil {
			t.Fatalf("decodificar cabecalho: %v", erro)
		}
		if string(cabecalhoJson) != `{"alg":"Ed25519","typ":"JWT"}` {
			t.Fatalf("cabecalho inesperado: %s", cabecalhoJson)
		}
	})
}

func TestRecusarTokenInvalido(t *testing.T) {
	chavePublica, chavePrivada := gerarParDeChaves(t)
	_, outraChavePrivada := gerarParDeChaves(t)
	validador := NovoValidador(chavePublica, relogioFixo(momentoEmissao.Add(time.Minute)))
	cabecalhoValido := cabecalhoToken{Algoritmo: algoritmoAssinatura, Tipo: tipoToken}
	tokenValido := montarTokenAssinado(t, chavePrivada, cabecalhoValido, reivindicacoesValidas())
	partesTokenValido := strings.Split(tokenValido, ".")

	t.Run("deve recusar token sem as 3 partes", func(t *testing.T) {
		verificarTokenRecusado(t, validador, partesTokenValido[0]+"."+partesTokenValido[1])
	})

	t.Run("deve recusar token com alg none e sem assinatura", func(t *testing.T) {
		cabecalhoNone, erro := codificarParteJson(cabecalhoToken{Algoritmo: "none", Tipo: tipoToken})
		if erro != nil {
			t.Fatalf("codificar: %v", erro)
		}
		verificarTokenRecusado(t, validador, cabecalhoNone+"."+partesTokenValido[1]+".")
	})

	t.Run("deve recusar o identificador obsoleto EdDSA mesmo com assinatura valida", func(t *testing.T) {
		token := montarTokenAssinado(t, chavePrivada, cabecalhoToken{Algoritmo: "EdDSA", Tipo: tipoToken}, reivindicacoesValidas())
		verificarTokenRecusado(t, validador, token)
	})

	t.Run("deve recusar HS256 assinado com a chave publica como segredo", func(t *testing.T) {
		cabecalhoHmac, erro := codificarParteJson(cabecalhoToken{Algoritmo: "HS256", Tipo: tipoToken})
		if erro != nil {
			t.Fatalf("codificar: %v", erro)
		}
		conteudoAssinado := cabecalhoHmac + "." + partesTokenValido[1]
		calculadoraHmac := hmac.New(sha256.New, chavePublica)
		calculadoraHmac.Write([]byte(conteudoAssinado))
		assinaturaHmac := base64.RawURLEncoding.EncodeToString(calculadoraHmac.Sum(nil))
		verificarTokenRecusado(t, validador, conteudoAssinado+"."+assinaturaHmac)
	})

	t.Run("deve recusar token assinado por outra chave", func(t *testing.T) {
		verificarTokenRecusado(t, validador, montarTokenAssinado(t, outraChavePrivada, cabecalhoValido, reivindicacoesValidas()))
	})

	t.Run("deve recusar token com as reivindicacoes alteradas depois da assinatura", func(t *testing.T) {
		reivindicacoesAlteradas := reivindicacoesValidas()
		reivindicacoesAlteradas.Sujeito = "0193f0d2-5c1e-7a3b-9d4f-000000000000"
		reivindicacoesCodificadas, erro := codificarParteJson(reivindicacoesAlteradas)
		if erro != nil {
			t.Fatalf("codificar: %v", erro)
		}
		verificarTokenRecusado(t, validador, partesTokenValido[0]+"."+reivindicacoesCodificadas+"."+partesTokenValido[2])
	})

	t.Run("deve recusar assinatura com preenchimento de base64", func(t *testing.T) {
		verificarTokenRecusado(t, validador, tokenValido+"=")
	})

	t.Run("deve recusar cabecalho com campo desconhecido", func(t *testing.T) {
		cabecalhoComCampoExtra := map[string]string{"alg": algoritmoAssinatura, "typ": tipoToken, "crit": "exp"}
		verificarTokenRecusado(t, validador, montarTokenAssinado(t, chavePrivada, cabecalhoComCampoExtra, reivindicacoesValidas()))
	})

	t.Run("deve recusar cabecalho sem typ JWT", func(t *testing.T) {
		verificarTokenRecusado(t, validador, montarTokenAssinado(t, chavePrivada, map[string]string{"alg": algoritmoAssinatura}, reivindicacoesValidas()))
	})

	casosReivindicacoesInvalidas := []struct {
		descricao string
		alterar   func(reivindicacoes *reivindicacoesToken)
	}{
		{"deve recusar emissor diferente de fiapx-autenticacao", func(reivindicacoes *reivindicacoesToken) { reivindicacoes.Emissor = "outro-emissor" }},
		{"deve recusar audiencia diferente de fiapx", func(reivindicacoes *reivindicacoesToken) { reivindicacoes.Audiencia = "outra-audiencia" }},
		{"deve recusar sujeito que nao e UUID", func(reivindicacoes *reivindicacoesToken) { reivindicacoes.Sujeito = "maria.silva" }},
		{"deve recusar token sem e-mail", func(reivindicacoes *reivindicacoesToken) { reivindicacoes.Email = "" }},
		{"deve recusar token sem nome de usuario", func(reivindicacoes *reivindicacoesToken) { reivindicacoes.NomeUsuario = "" }},
		{"deve recusar token sem expiracao", func(reivindicacoes *reivindicacoesToken) { reivindicacoes.ExpiraEm = 0 }},
	}
	for _, caso := range casosReivindicacoesInvalidas {
		t.Run(caso.descricao, func(t *testing.T) {
			reivindicacoes := reivindicacoesValidas()
			caso.alterar(&reivindicacoes)
			verificarTokenRecusado(t, validador, montarTokenAssinado(t, chavePrivada, cabecalhoValido, reivindicacoes))
		})
	}

	t.Run("deve recusar reivindicacao desconhecida", func(t *testing.T) {
		reivindicacoesComCampoExtra := map[string]any{
			"iss": IdentificadorEmissor, "aud": IdentificadorAudiencia, "sub": identidadeTeste().IdentificadorUsuario.String(),
			"nomeUsuario": "maria.silva", "email": "maria@exemplo.com", "iat": momentoEmissao.Unix(),
			"exp": momentoEmissao.Add(validadeTeste).Unix(), "admin": true,
		}
		verificarTokenRecusado(t, validador, montarTokenAssinado(t, chavePrivada, cabecalhoValido, reivindicacoesComCampoExtra))
	})
}

func TestExpiracaoDoToken(t *testing.T) {
	chavePublica, chavePrivada := gerarParDeChaves(t)
	tokenValido := montarTokenAssinado(t, chavePrivada, cabecalhoToken{Algoritmo: algoritmoAssinatura, Tipo: tipoToken}, reivindicacoesValidas())
	momentoExpiracao := momentoEmissao.Add(validadeTeste)

	t.Run("deve aceitar token expirado ha menos que a tolerancia de relogio", func(t *testing.T) {
		validador := NovoValidador(chavePublica, relogioFixo(momentoExpiracao.Add(toleranciaRelogio)))
		if _, erro := validador.Validar(tokenValido); erro != nil {
			t.Fatalf("esperava aceitar, recebeu %v", erro)
		}
	})

	t.Run("deve recusar token expirado ha mais que a tolerancia de relogio", func(t *testing.T) {
		validador := NovoValidador(chavePublica, relogioFixo(momentoExpiracao.Add(toleranciaRelogio+time.Second)))
		verificarTokenRecusado(t, validador, tokenValido)
	})
}

func TestCodificacaoDasChaves(t *testing.T) {
	chavePublica, chavePrivada := gerarParDeChaves(t)

	t.Run("deve recuperar a mesma chave privada depois de codificar", func(t *testing.T) {
		chaveCodificada, erro := CodificarChavePrivada(chavePrivada)
		if erro != nil {
			t.Fatalf("codificar: %v", erro)
		}
		chaveDecodificada, erro := DecodificarChavePrivada(chaveCodificada)
		if erro != nil {
			t.Fatalf("decodificar: %v", erro)
		}
		if !chaveDecodificada.Equal(chavePrivada) {
			t.Fatal("chave privada diferente")
		}
	})

	t.Run("deve recuperar a mesma chave publica depois de codificar", func(t *testing.T) {
		chaveCodificada, erro := CodificarChavePublica(chavePublica)
		if erro != nil {
			t.Fatalf("codificar: %v", erro)
		}
		chaveDecodificada, erro := DecodificarChavePublica(chaveCodificada)
		if erro != nil {
			t.Fatalf("decodificar: %v", erro)
		}
		if !chaveDecodificada.Equal(chavePublica) {
			t.Fatal("chave publica diferente")
		}
	})

	t.Run("deve recusar chave que nao esta em base64", func(t *testing.T) {
		if _, erro := DecodificarChavePrivada("isto nao e base64!"); erro == nil {
			t.Fatal("esperava erro")
		}
	})
}
