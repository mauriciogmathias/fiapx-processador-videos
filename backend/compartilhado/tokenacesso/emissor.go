package tokenacesso

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"time"
)

// TokenEmitido e o token pronto para devolver ao usuario, com o momento em que expira.
type TokenEmitido struct {
	Token    string
	ExpiraEm time.Time
}

// Emissor assina tokens. So o servico de autenticacao tem a chave privada (ADR 0007).
type Emissor struct {
	chavePrivada ed25519.PrivateKey
	validade     time.Duration
	obterAgora   func() time.Time
}

func NovoEmissor(chavePrivada ed25519.PrivateKey, validade time.Duration, obterAgora func() time.Time) *Emissor {
	return &Emissor{chavePrivada: chavePrivada, validade: validade, obterAgora: obterAgora}
}

func (emissor *Emissor) Emitir(identidade Identidade) (TokenEmitido, error) {
	emitidoEm := emissor.obterAgora().UTC().Truncate(time.Second)
	expiraEm := emitidoEm.Add(emissor.validade)

	cabecalhoCodificado, erro := codificarParteJson(cabecalhoToken{Algoritmo: algoritmoAssinatura, Tipo: tipoToken})
	if erro != nil {
		return TokenEmitido{}, fmt.Errorf("codificar cabecalho do token: %w", erro)
	}
	reivindicacoesCodificadas, erro := codificarParteJson(reivindicacoesToken{
		Emissor:     IdentificadorEmissor,
		Audiencia:   IdentificadorAudiencia,
		Sujeito:     identidade.IdentificadorUsuario.String(),
		NomeUsuario: identidade.NomeUsuario,
		Email:       identidade.Email,
		EmitidoEm:   emitidoEm.Unix(),
		ExpiraEm:    expiraEm.Unix(),
	})
	if erro != nil {
		return TokenEmitido{}, fmt.Errorf("codificar reivindicacoes do token: %w", erro)
	}

	conteudoAssinado := cabecalhoCodificado + "." + reivindicacoesCodificadas
	assinatura := ed25519.Sign(emissor.chavePrivada, []byte(conteudoAssinado))
	token := conteudoAssinado + "." + base64.RawURLEncoding.EncodeToString(assinatura)
	return TokenEmitido{Token: token, ExpiraEm: expiraEm}, nil
}

func codificarParteJson(valor any) (string, error) {
	conteudoJson, erro := json.Marshal(valor)
	if erro != nil {
		return "", erro
	}
	return base64.RawURLEncoding.EncodeToString(conteudoJson), nil
}
