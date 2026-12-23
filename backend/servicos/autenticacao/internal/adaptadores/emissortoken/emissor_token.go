// Package emissortoken liga o caso de uso de login ao emissor de JWT compartilhado.
package emissortoken

import (
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/tokenacesso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

type EmissorTokenJwt struct {
	emissor *tokenacesso.Emissor
}

func NovoEmissorTokenJwt(emissor *tokenacesso.Emissor) *EmissorTokenJwt {
	return &EmissorTokenJwt{emissor: emissor}
}

func (emissorToken *EmissorTokenJwt) Emitir(usuario dominio.Usuario) (casosdeuso.TokenAcesso, error) {
	tokenEmitido, erro := emissorToken.emissor.Emitir(tokenacesso.Identidade{
		IdentificadorUsuario: usuario.Identificador,
		NomeUsuario:          usuario.NomeUsuario,
		Email:                usuario.Email,
	})
	if erro != nil {
		return casosdeuso.TokenAcesso{}, erro
	}
	return casosdeuso.TokenAcesso{Token: tokenEmitido.Token, ExpiraEm: tokenEmitido.ExpiraEm}, nil
}
