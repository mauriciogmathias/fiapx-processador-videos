package casosdeuso

import (
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

// O dominio nao importa o pacote da fila, por isso repete os codigos de motivo. Se os dois lados
// divergirem, um video.falhou seria descartado e o video ficaria preso em PROCESSANDO.
func TestMotivosDoDominioSeguemOContrato(t *testing.T) {
	t.Run("deve ter os mesmos codigos de motivo no dominio e no contrato de eventos", func(t *testing.T) {
		pares := map[dominio.MotivoErro]string{
			dominio.MotivoVideoIlegivel:       eventos.MotivoVideoIlegivel,
			dominio.MotivoFormatoNaoPermitido: eventos.MotivoFormatoNaoPermitido,
			dominio.MotivoDuracaoExcedida:     eventos.MotivoDuracaoExcedida,
			dominio.MotivoFalhaProcessamento:  eventos.MotivoFalhaProcessamento,
		}
		for motivoDominio, motivoContrato := range pares {
			if string(motivoDominio) != motivoContrato || !motivoDominio.Conhecido() {
				t.Fatalf("o dominio tem %q e o contrato %q", motivoDominio, motivoContrato)
			}
		}
	})
}
