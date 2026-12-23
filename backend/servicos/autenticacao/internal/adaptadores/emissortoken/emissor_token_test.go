package emissortoken

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/tokenacesso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

func TestEmitirToken(t *testing.T) {
	t.Run("deve emitir token que o validador compartilhado aceita, com os dados do usuario", func(t *testing.T) {
		chavePublica, chavePrivada, erro := ed25519.GenerateKey(rand.Reader)
		if erro != nil {
			t.Fatalf("gerar chaves: %v", erro)
		}
		agora := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
		obterAgora := func() time.Time { return agora }
		emissorToken := NovoEmissorTokenJwt(tokenacesso.NovoEmissor(chavePrivada, time.Hour, obterAgora))
		usuario := dominio.Usuario{Identificador: uuid.NewV7(), NomeUsuario: "maria.silva", Email: "maria@exemplo.com"}

		tokenAcesso, erro := emissorToken.Emitir(usuario)
		if erro != nil {
			t.Fatalf("emitir: %v", erro)
		}
		identidade, erro := tokenacesso.NovoValidador(chavePublica, obterAgora).Validar(tokenAcesso.Token)
		if erro != nil {
			t.Fatalf("validar: %v", erro)
		}
		if identidade.IdentificadorUsuario != usuario.Identificador || identidade.NomeUsuario != usuario.NomeUsuario || identidade.Email != usuario.Email {
			t.Fatalf("identidade diferente do usuario: %+v", identidade)
		}
		if !tokenAcesso.ExpiraEm.Equal(agora.Add(time.Hour)) {
			t.Fatalf("expiracao inesperada: %v", tokenAcesso.ExpiraEm)
		}
	})
}
