// Package dominio guarda as regras do processamento de um video: o que pode ser processado
// (RL07, RL14), quantos frames sao esperados e onde fica o resultado. E Go puro.
package dominio

import (
	"errors"
	"slices"
	"strings"
	"time"
	"uuid"
)

// Falhas permanentes: repetir nao muda o resultado, entao o video vai para ERRO com o codigo
// correspondente (docs/contratos/eventos.md).
var (
	ErroVideoIlegivel       = errors.New("o arquivo nao e um video legivel")
	ErroFormatoNaoPermitido = errors.New("o formato real do arquivo nao e permitido")
	ErroDuracaoExcedida     = errors.New("o video passa da duracao maxima")
)

// formatosPermitidos sao os nomes que o ffprobe da aos conteineres aceitos no envio (RL07): mp4 e
// mov, avi, mkv e webm, wmv e flv. O envio confere so a extensao e a assinatura; aqui vale o
// formato real.
var formatosPermitidos = []string{
	"mov,mp4,m4a,3gp,3g2,mj2",
	"avi",
	"matroska,webm",
	"asf",
	"flv",
}

const (
	prefixoObjetosZip = "zips/"
	extensaoZip       = ".zip"
	separadorNomes    = ","
)

// InformacoesVideo e o que o ffprobe revela do arquivo. Alguns conteineres, como o webm gravado
// pelo navegador, nao informam a duracao.
type InformacoesVideo struct {
	NomeFormato      string
	PossuiFluxoVideo bool
	Duracao          time.Duration
	DuracaoConhecida bool
}

// NomeDemultiplexador e o nome curto do formato, que o ffmpeg recebe para ler o arquivo com o
// mesmo formato que o ffprobe aprovou, sem adivinhar de novo pelo conteudo.
func (informacoes InformacoesVideo) NomeDemultiplexador() string {
	nome, _, _ := strings.Cut(informacoes.NomeFormato, separadorNomes)
	return nome
}

// LimitesProcessamento vem da configuracao: duracao maxima de 10 min (RL14).
type LimitesProcessamento struct {
	DuracaoMaxima time.Duration
}

// QuantidadeMaximaFrames e a duracao maxima em segundos, porque o ffmpeg extrai 1 frame por
// segundo (RL07): 10 min dao ate 600 frames.
func (limites LimitesProcessamento) QuantidadeMaximaFrames() int {
	return int(limites.DuracaoMaxima / time.Second)
}

// VerificarVideo decide, antes de gastar CPU com o ffmpeg, se o video pode ser processado. A duracao
// e arredondada para o segundo, como o ffmpeg faz ao extrair os frames: um video de 10 min exatos
// pode medir 600,03 s, por causa do audio ou da taxa de quadros, e rende os mesmos 600 frames.
func (limites LimitesProcessamento) VerificarVideo(informacoes InformacoesVideo) error {
	if !slices.Contains(formatosPermitidos, informacoes.NomeFormato) {
		return ErroFormatoNaoPermitido
	}
	if !informacoes.PossuiFluxoVideo {
		return ErroVideoIlegivel
	}
	if informacoes.DuracaoConhecida && informacoes.Duracao.Round(time.Second) > limites.DuracaoMaxima {
		return ErroDuracaoExcedida
	}
	return nil
}

// VerificarQuantidadeFrames confere o que o ffmpeg extraiu. Nenhum frame quer dizer que nao ha
// imagem decodificavel; mais que o maximo quer dizer que a duracao passou do limite num video
// cuja duracao o ffprobe nao conhecia.
func (limites LimitesProcessamento) VerificarQuantidadeFrames(quantidadeFrames int) error {
	if quantidadeFrames == 0 {
		return ErroVideoIlegivel
	}
	if quantidadeFrames > limites.QuantidadeMaximaFrames() {
		return ErroDuracaoExcedida
	}
	return nil
}

// MontarChaveObjetoZip segue docs/contratos/modelo-de-dados.md. A chave fixa por video torna o
// reprocessamento idempotente: uma nova tentativa sobrescreve o mesmo zip.
func MontarChaveObjetoZip(identificadorVideo uuid.UUID) string {
	return prefixoObjetosZip + identificadorVideo.String() + extensaoZip
}
