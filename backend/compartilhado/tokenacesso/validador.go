package tokenacesso

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"
	"uuid"
)

// toleranciaRelogio absorve pequenas diferencas de relogio entre os servicos (ADR 0016).
const toleranciaRelogio = 5 * time.Second

const quantidadePartesToken = 3

// Validador confere tokens com a chave publica. Os servicos que validam nao conseguem emitir.
type Validador struct {
	chavePublica ed25519.PublicKey
	obterAgora   func() time.Time
}

func NovoValidador(chavePublica ed25519.PublicKey, obterAgora func() time.Time) *Validador {
	return &Validador{chavePublica: chavePublica, obterAgora: obterAgora}
}

// Validar confere, nesta ordem: formato, algoritmo, assinatura e so entao as reivindicacoes.
// O algoritmo aceito e fixo (Ed25519): o que o cabecalho declara nunca escolhe a verificacao.
func (validador *Validador) Validar(token string) (Identidade, error) {
	partes := strings.Split(token, ".")
	if len(partes) != quantidadePartesToken {
		return Identidade{}, recusarToken("o token nao tem 3 partes")
	}
	cabecalhoCodificado, reivindicacoesCodificadas, assinaturaCodificada := partes[0], partes[1], partes[2]

	if erro := validarCabecalho(cabecalhoCodificado); erro != nil {
		return Identidade{}, erro
	}
	if erro := validador.validarAssinatura(cabecalhoCodificado+"."+reivindicacoesCodificadas, assinaturaCodificada); erro != nil {
		return Identidade{}, erro
	}
	reivindicacoes, erro := decodificarReivindicacoes(reivindicacoesCodificadas)
	if erro != nil {
		return Identidade{}, erro
	}
	return validador.validarReivindicacoes(reivindicacoes)
}

func validarCabecalho(cabecalhoCodificado string) error {
	var cabecalho cabecalhoToken
	if erro := decodificarParteJson(cabecalhoCodificado, &cabecalho); erro != nil {
		return recusarToken("cabecalho ilegivel")
	}
	if cabecalho.Algoritmo != algoritmoAssinatura {
		return recusarToken("algoritmo diferente de " + algoritmoAssinatura)
	}
	if cabecalho.Tipo != tipoToken {
		return recusarToken("tipo diferente de " + tipoToken)
	}
	return nil
}

func (validador *Validador) validarAssinatura(conteudoAssinado string, assinaturaCodificada string) error {
	assinatura, erro := base64.RawURLEncoding.Strict().DecodeString(assinaturaCodificada)
	if erro != nil {
		return recusarToken("assinatura ilegivel")
	}
	if !ed25519.Verify(validador.chavePublica, []byte(conteudoAssinado), assinatura) {
		return recusarToken("assinatura nao confere")
	}
	return nil
}

func decodificarReivindicacoes(reivindicacoesCodificadas string) (reivindicacoesToken, error) {
	var reivindicacoes reivindicacoesToken
	if erro := decodificarParteJson(reivindicacoesCodificadas, &reivindicacoes); erro != nil {
		return reivindicacoesToken{}, recusarToken("reivindicacoes ilegiveis")
	}
	return reivindicacoes, nil
}

func (validador *Validador) validarReivindicacoes(reivindicacoes reivindicacoesToken) (Identidade, error) {
	agora := validador.obterAgora()
	if agora.After(time.Unix(reivindicacoes.ExpiraEm, 0).Add(toleranciaRelogio)) {
		return Identidade{}, recusarToken("token expirado")
	}
	if reivindicacoes.Emissor != IdentificadorEmissor {
		return Identidade{}, recusarToken("emissor desconhecido")
	}
	if reivindicacoes.Audiencia != IdentificadorAudiencia {
		return Identidade{}, recusarToken("audiencia diferente")
	}
	identificadorUsuario, erro := uuid.Parse(reivindicacoes.Sujeito)
	if erro != nil {
		return Identidade{}, recusarToken("sujeito nao e um UUID")
	}
	if reivindicacoes.NomeUsuario == "" || reivindicacoes.Email == "" {
		return Identidade{}, recusarToken("nome de usuario ou e-mail ausente")
	}
	return Identidade{
		IdentificadorUsuario: identificadorUsuario,
		NomeUsuario:          reivindicacoes.NomeUsuario,
		Email:                reivindicacoes.Email,
	}, nil
}

// decodificarParteJson recusa base64 com preenchimento ou bits sobrando e campos desconhecidos,
// para que cada token tenha uma unica forma valida.
func decodificarParteJson(parteCodificada string, destino any) error {
	conteudoJson, erro := base64.RawURLEncoding.Strict().DecodeString(parteCodificada)
	if erro != nil {
		return erro
	}
	return json.Unmarshal(conteudoJson, destino, json.RejectUnknownMembers(true))
}

func recusarToken(motivo string) error {
	return fmt.Errorf("%w: %s", ErroTokenInvalido, motivo)
}
