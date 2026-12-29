// Package infraestrutura le a configuracao do servico de notificacao das variaveis de ambiente.
package infraestrutura

import (
	"errors"
	"fmt"
	"net/mail"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/bancodedados"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/configuracao"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/adaptadores/enviadorsmtp"
)

const (
	portaHttpPadrao = "8080"
	remetentePadrao = "FIAP X <nao-responda@fiapx.example>"
	// Menor que o tempo maximo do tratamento da mensagem, para sobrar tempo de gravar o registro.
	tempoMaximoSmtp = 20 * time.Second
)

type Configuracao struct {
	Banco      bancodedados.Configuracao
	Mensageria mensageria.Configuracao
	Smtp       enviadorsmtp.Configuracao
	PortaHttp  string
	// EnderecoRastreamento vazio desliga o rastreamento.
	EnderecoRastreamento string
	// EnderecoPublico e o da pagina, usado no link dos avisos de video (RF08, RL19).
	EnderecoPublico string
}

// LerConfiguracao falha com a lista de todas as variaveis com problema.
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
		Smtp:                 lerConfiguracaoSmtp(&leitor),
		PortaHttp:            leitor.LerTextoOuPadrao("PORTA_HTTP", portaHttpPadrao),
		EnderecoRastreamento: leitor.LerEnderecoHttpOpcional("ENDERECO_RASTREAMENTO"),
		EnderecoPublico:      leitor.LerEnderecoHttpObrigatorio("ENDERECO_PUBLICO"),
	}
	if erro := leitor.Erro(); erro != nil {
		return Configuracao{}, erro
	}
	return configuracaoLida, nil
}

func lerConfiguracaoSmtp(leitor *configuracao.LeitorVariaveis) enviadorsmtp.Configuracao {
	configuracaoSmtp := enviadorsmtp.Configuracao{
		Endereco:       leitor.LerTextoObrigatorio("ENDERECO_SMTP"),
		EnderecoSemTls: leitor.LerTextoOuPadrao("ENDERECO_SMTP_SEM_TLS", ""),
		Usuario:        leitor.LerTextoOuPadrao("USUARIO_SMTP", ""),
		Senha:          leitor.LerTextoOuPadrao("SENHA_SMTP", ""),
		TempoMaximo:    tempoMaximoSmtp,
	}
	if (configuracaoSmtp.Usuario == "") != (configuracaoSmtp.Senha == "") {
		leitor.RegistrarErro(errors.New("as variaveis USUARIO_SMTP e SENHA_SMTP precisam ser definidas juntas"))
	}
	remetente, erro := mail.ParseAddress(leitor.LerTextoOuPadrao("REMETENTE_EMAIL", remetentePadrao))
	if erro != nil {
		leitor.RegistrarErro(fmt.Errorf("a variavel REMETENTE_EMAIL e invalida: %w", erro))
		return configuracaoSmtp
	}
	configuracaoSmtp.Remetente = *remetente
	return configuracaoSmtp
}
