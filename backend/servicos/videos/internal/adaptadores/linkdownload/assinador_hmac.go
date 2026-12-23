// Package linkdownload assina e confere o token do link temporario de download com
// HMAC-SHA256 da biblioteca padrao (ADR 0009).
package linkdownload

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
)

// finalidade entra na mensagem assinada para a chave nunca valer para outro uso.
const finalidade = "link-download"

const separadorToken = "."

// AssinadorHmac gera tokens no formato <expiracao em segundos>.<assinatura>, com a assinatura
// cobrindo o video e a expiracao: trocar qualquer um invalida o token.
type AssinadorHmac struct {
	chave []byte
}

func NovoAssinadorHmac(chave []byte) *AssinadorHmac {
	return &AssinadorHmac{chave: chave}
}

func (assinador *AssinadorHmac) Assinar(identificadorVideo uuid.UUID, expiraEm time.Time) string {
	expiracao := strconv.FormatInt(expiraEm.Unix(), 10)
	return expiracao + separadorToken + base64.RawURLEncoding.EncodeToString(assinador.calcularAssinatura(identificadorVideo, expiracao))
}

// Verificar confere a assinatura antes da expiracao e compara em tempo constante (ADR 0016).
func (assinador *AssinadorHmac) Verificar(identificadorVideo uuid.UUID, token string, agora time.Time) error {
	expiracao, assinaturaCodificada, separado := strings.Cut(token, separadorToken)
	if !separado {
		return casosdeuso.ErroLinkInvalido
	}
	assinatura, erro := base64.RawURLEncoding.DecodeString(assinaturaCodificada)
	if erro != nil || !hmac.Equal(assinatura, assinador.calcularAssinatura(identificadorVideo, expiracao)) {
		return casosdeuso.ErroLinkInvalido
	}
	expiraEmSegundos, erro := strconv.ParseInt(expiracao, 10, 64)
	if erro != nil || !agora.Before(time.Unix(expiraEmSegundos, 0)) {
		return casosdeuso.ErroLinkInvalido
	}
	return nil
}

func (assinador *AssinadorHmac) calcularAssinatura(identificadorVideo uuid.UUID, expiracao string) []byte {
	mensagem := hmac.New(sha256.New, assinador.chave)
	mensagem.Write([]byte(finalidade + "|" + identificadorVideo.String() + "|" + expiracao))
	return mensagem.Sum(nil)
}
