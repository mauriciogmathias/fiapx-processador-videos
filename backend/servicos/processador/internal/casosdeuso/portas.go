// Package casosdeuso orquestra o processamento de um video: baixa, confere, extrai os frames,
// gera o zip, grava e publica o resultado. Fala com o mundo so pelas interfaces deste arquivo.
package casosdeuso

import (
	"context"
	"errors"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/dominio"
)

// ErroObjetoInexistente e o que o armazenamento devolve para uma chave que nao existe.
var ErroObjetoInexistente = errors.New("o objeto nao existe no armazenamento")

type ArmazenamentoObjetos interface {
	// BaixarParaArquivo grava o objeto no caminho; devolve ErroObjetoInexistente se ele nao existe.
	BaixarParaArquivo(contexto context.Context, chave string, caminhoDestino string) error
	GravarArquivo(contexto context.Context, chave string, caminhoOrigem string) error
}

// AnalisadorVideo le o arquivo com o ffprobe e devolve dominio.ErroVideoIlegivel quando ele nao
// e reconhecido como video. Qualquer outro erro, como o ffprobe nao rodar, e temporario.
type AnalisadorVideo interface {
	Analisar(contexto context.Context, caminhoVideo string) (dominio.InformacoesVideo, error)
}

// ExtratorFrames grava ate limiteFrames PNGs, 1 por segundo, numa pasta nova e devolve os
// caminhos em ordem. Le o arquivo com o formato que o ffprobe aprovou.
type ExtratorFrames interface {
	ExtrairFrames(contexto context.Context, caminhoVideo string, informacoes dominio.InformacoesVideo, pastaFrames string, limiteFrames int) ([]string, error)
}

type ResumoZip struct {
	QuantidadeFrames int
	TamanhoBytes     int64
}

type CompactadorFrames interface {
	Compactar(contexto context.Context, caminhosFrames []string, caminhoZip string) (ResumoZip, error)
	// LerResumoValido devolve falso para um zip que nao abre, e o motivo vai para o log: o video
	// e processado de novo, e o zip novo sobrescreve o antigo.
	LerResumoValido(contexto context.Context, caminhoZip string) (ResumoZip, bool)
}

type AreaTrabalho interface {
	CriarPasta() (string, error)
	// LiberarPasta apaga a pasta e o que tem dentro. Uma falha so vai para o log: o video ja foi
	// tratado, e repetir a mensagem por causa disso refaria o trabalho a toa.
	LiberarPasta(caminho string)
}

type ResultadoProcessamento struct {
	IdentificadorVideo uuid.UUID
	ChaveObjetoZip     string
	Resumo             ResumoZip
	Tentativa          int
}

// PublicadorEventos so devolve sucesso quando o broker aceitou o evento (docs/contratos/eventos.md).
type PublicadorEventos interface {
	PublicarProcessando(contexto context.Context, identificadorVideo uuid.UUID, tentativa int) error
	PublicarProcessado(contexto context.Context, resultado ResultadoProcessamento) error
	// PublicarFalhou recebe um dos erros permanentes do dominio, que vira o codigoMotivo.
	PublicarFalhou(contexto context.Context, identificadorVideo uuid.UUID, motivo error, tentativa int) error
}
