// Package infraestrutura le a configuracao do servico de videos das variaveis de ambiente.
package infraestrutura

import (
	"crypto/ed25519"
	"fmt"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/bancodedados"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/configuracao"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/tokenacesso"
)

const (
	portaHttpPadrao = "8080"
	bucketPadrao    = "fiapx-arquivos"
	// 500 MB (RL08).
	tamanhoMaximoVideoPadraoBytes = 500 << 20
	// Cada envio usa cerca de 33 MB de memoria (ADR 0017): 4 envios ficam perto de 130 MB.
	maximoEnviosSimultaneosPadrao = 4
	// 7 dias (RL15).
	prazoRetencaoPadrao             = 7 * 24 * time.Hour
	intervaloPublicacaoOutboxPadrao = time.Second
	tamanhoLoteOutboxPadrao         = 100
	creditosConsumoPadrao           = 10
)

type Configuracao struct {
	Banco                     bancodedados.Configuracao
	Mensageria                mensageria.Configuracao
	Armazenamento             armazenamento.Configuracao
	PortaHttp                 string
	ChavePublicaToken         ed25519.PublicKey
	TamanhoMaximoVideoBytes   int64
	MaximoEnviosSimultaneos   int
	PrazoRetencao             time.Duration
	IntervaloPublicacaoOutbox time.Duration
	TamanhoLoteOutbox         int
	CreditosConsumo           int32
}

// LerConfiguracao falha com a lista de todas as variaveis com problema; sem a chave publica o
// servico nao sobe, porque nao teria como validar o token (ADR 0016).
func LerConfiguracao() (Configuracao, error) {
	var leitor configuracao.LeitorVariaveis
	configuracaoLida := Configuracao{
		Banco: bancodedados.Configuracao{
			Endereco:  leitor.LerTextoObrigatorio("ENDERECO_BANCO"),
			NomeBanco: leitor.LerTextoObrigatorio("NOME_BANCO"),
			Usuario:   leitor.LerTextoObrigatorio("USUARIO_BANCO"),
			Senha:     leitor.LerTextoObrigatorio("SENHA_BANCO"),
		},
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
		PortaHttp:                 leitor.LerTextoOuPadrao("PORTA_HTTP", portaHttpPadrao),
		TamanhoMaximoVideoBytes:   leitor.LerInteiroPositivoOuPadrao("TAMANHO_MAXIMO_VIDEO_BYTES", tamanhoMaximoVideoPadraoBytes),
		MaximoEnviosSimultaneos:   int(leitor.LerInteiroPositivoOuPadrao("MAXIMO_ENVIOS_SIMULTANEOS", maximoEnviosSimultaneosPadrao)),
		PrazoRetencao:             leitor.LerDuracaoOuPadrao("PRAZO_RETENCAO", prazoRetencaoPadrao),
		IntervaloPublicacaoOutbox: leitor.LerDuracaoOuPadrao("INTERVALO_PUBLICACAO_OUTBOX", intervaloPublicacaoOutboxPadrao),
		TamanhoLoteOutbox:         int(leitor.LerInteiroPositivoOuPadrao("TAMANHO_LOTE_OUTBOX", tamanhoLoteOutboxPadrao)),
		CreditosConsumo:           int32(leitor.LerInteiroPositivoOuPadrao("CREDITOS_CONSUMO", creditosConsumoPadrao)),
	}
	if chaveCodificada := leitor.LerTextoObrigatorio("CHAVE_PUBLICA_TOKEN"); chaveCodificada != "" {
		chavePublica, erro := tokenacesso.DecodificarChavePublica(chaveCodificada)
		if erro != nil {
			leitor.RegistrarErro(fmt.Errorf("a variavel CHAVE_PUBLICA_TOKEN e invalida: %w", erro))
		}
		configuracaoLida.ChavePublicaToken = chavePublica
	}
	if erro := leitor.Erro(); erro != nil {
		return Configuracao{}, erro
	}
	return configuracaoLida, nil
}
