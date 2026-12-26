package casosdeuso

import (
	"io"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

// leitorLimitado interrompe o envio ao passar do tamanho maximo, sem esperar o arquivo inteiro
// chegar ao armazenamento. O armazenamento pode embrulhar o erro; por isso o estouro tambem fica
// registrado em excedeuLimite.
type leitorLimitado struct {
	leitor         io.Reader
	bytesRestantes int64
	excedeuLimite  bool
}

func (limitado *leitorLimitado) Read(destino []byte) (int, error) {
	if limitado.bytesRestantes < 0 {
		limitado.excedeuLimite = true
		return 0, dominio.ErroArquivoMuitoGrande
	}
	// Le um byte alem do limite, para distinguir "exatamente no limite" de "acima dele".
	if int64(len(destino)) > limitado.bytesRestantes+1 {
		destino = destino[:limitado.bytesRestantes+1]
	}
	lidos, erro := limitado.leitor.Read(destino)
	limitado.bytesRestantes -= int64(lidos)
	if limitado.bytesRestantes < 0 {
		limitado.excedeuLimite = true
		return 0, dominio.ErroArquivoMuitoGrande
	}
	return lidos, erro
}
