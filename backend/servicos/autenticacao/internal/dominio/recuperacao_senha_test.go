package dominio

import (
	"testing"
	"time"
	"uuid"
)

func TestNovaRecuperacaoSenha(t *testing.T) {
	agora := time.Date(2026, time.December, 22, 17, 0, 0, 0, time.UTC)
	identificadorUsuario := uuid.NewV7()

	t.Run("deve guardar so o hash do codigo e vencer no fim da validade", func(t *testing.T) {
		recuperacao, codigo := NovaRecuperacaoSenha(identificadorUsuario, 30*time.Minute, agora)
		esperada := RecuperacaoSenha{IdentificadorUsuario: identificadorUsuario, HashCodigo: CalcularHashCodigo(codigo), CriadaEm: agora, ExpiraEm: agora.Add(30 * time.Minute)}
		if recuperacao != esperada || recuperacao.HashCodigo == codigo {
			t.Fatalf("recuperacao inesperada: %+v", recuperacao)
		}
	})

	t.Run("deve gerar um codigo diferente a cada pedido", func(t *testing.T) {
		_, primeiroCodigo := NovaRecuperacaoSenha(identificadorUsuario, time.Minute, agora)
		_, segundoCodigo := NovaRecuperacaoSenha(identificadorUsuario, time.Minute, agora)
		if primeiroCodigo == segundoCodigo {
			t.Fatal("os codigos deviam ser diferentes")
		}
	})
}
