package casosdeuso

import (
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/iotest"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

func TestLeitorLimitado(t *testing.T) {
	t.Run("deve entregar tudo quando o conteudo cabe no limite, mesmo lido de um byte em um byte", func(t *testing.T) {
		conteudo := bytes.Repeat([]byte("a"), 10)
		limitado := &leitorLimitado{leitor: iotest.OneByteReader(bytes.NewReader(conteudo)), bytesRestantes: 10}
		lido, erro := io.ReadAll(limitado)
		if erro != nil || !bytes.Equal(lido, conteudo) || limitado.excedeuLimite {
			t.Fatalf("lido=%d erro=%v excedeu=%v", len(lido), erro, limitado.excedeuLimite)
		}
	})

	t.Run("deve interromper ao passar um byte do limite", func(t *testing.T) {
		limitado := &leitorLimitado{leitor: bytes.NewReader(bytes.Repeat([]byte("a"), 11)), bytesRestantes: 10}
		_, erro := io.ReadAll(limitado)
		if !errors.Is(erro, dominio.ErroArquivoMuitoGrande) || !limitado.excedeuLimite {
			t.Fatalf("esperava ErroArquivoMuitoGrande, recebeu %v", erro)
		}
	})

	t.Run("deve continuar recusando depois de passar do limite", func(t *testing.T) {
		limitado := &leitorLimitado{leitor: iotest.OneByteReader(bytes.NewReader(bytes.Repeat([]byte("a"), 20))), bytesRestantes: 2}
		if _, erro := io.ReadAll(limitado); !errors.Is(erro, dominio.ErroArquivoMuitoGrande) {
			t.Fatalf("esperava ErroArquivoMuitoGrande, recebeu %v", erro)
		}
		if lidos, erro := limitado.Read(make([]byte, 4)); lidos != 0 || !errors.Is(erro, dominio.ErroArquivoMuitoGrande) {
			t.Fatalf("esperava a recusa de novo, recebeu %d %v", lidos, erro)
		}
	})
}
