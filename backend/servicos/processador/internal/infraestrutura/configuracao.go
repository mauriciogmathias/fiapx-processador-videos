// Package infraestrutura le a configuracao do processador das variaveis de ambiente.
package infraestrutura

import (
	"os"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/configuracao"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
)

const (
	bucketPadrao    = "fiapx-arquivos"
	portaHttpPadrao = "8080"
	// 10 minutos (RL14).
	duracaoMaximaVideoPadrao = 10 * time.Minute
	// Sempre menor que o tempo de consumo da fila (10 min), que nao conta para o limite de
	// entregas (ADR 0018).
	tempoMaximoFfmpegPadrao = 3 * time.Minute
)

type Configuracao struct {
	Mensageria         mensageria.Configuracao
	Armazenamento      armazenamento.Configuracao
	DuracaoMaximaVideo time.Duration
	TempoMaximoFfmpeg  time.Duration
	PastaTrabalho      string
	PortaHttp          string
	// EnderecoRastreamento vazio desliga o rastreamento.
	EnderecoRastreamento string
}

// LerConfiguracao falha com a lista de todas as variaveis com problema.
func LerConfiguracao() (Configuracao, error) {
	var leitor configuracao.LeitorVariaveis
	configuracaoLida := Configuracao{
		Mensageria: mensageria.Configuracao{
			Endereco: leitor.LerTextoObrigatorio("ENDERECO_RABBITMQ"),
			Usuario:  leitor.LerTextoObrigatorio("USUARIO_RABBITMQ"),
			Senha:    leitor.LerTextoObrigatorio("SENHA_RABBITMQ"),
		},
		Armazenamento: armazenamento.Configuracao{
			Endereco:     leitor.LerTextoObrigatorio("ENDERECO_ARMAZENAMENTO"),
			ChaveAcesso:  leitor.LerTextoObrigatorio("CHAVE_ACESSO_ARMAZENAMENTO"),
			ChaveSecreta: leitor.LerTextoObrigatorio("CHAVE_SECRETA_ARMAZENAMENTO"),
			Bucket:       leitor.LerTextoOuPadrao("BUCKET_ARMAZENAMENTO", bucketPadrao),
		},
		DuracaoMaximaVideo:   leitor.LerDuracaoOuPadrao("DURACAO_MAXIMA_VIDEO", duracaoMaximaVideoPadrao),
		TempoMaximoFfmpeg:    leitor.LerDuracaoOuPadrao("TEMPO_MAXIMO_FFMPEG", tempoMaximoFfmpegPadrao),
		PastaTrabalho:        leitor.LerTextoOuPadrao("PASTA_TRABALHO", os.TempDir()),
		PortaHttp:            leitor.LerTextoOuPadrao("PORTA_HTTP", portaHttpPadrao),
		EnderecoRastreamento: leitor.LerEnderecoHttpOpcional("ENDERECO_RASTREAMENTO"),
	}
	if erro := leitor.Erro(); erro != nil {
		return Configuracao{}, erro
	}
	return configuracaoLida, nil
}
