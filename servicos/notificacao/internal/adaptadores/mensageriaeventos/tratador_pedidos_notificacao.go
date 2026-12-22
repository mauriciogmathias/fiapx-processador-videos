// Package mensageriaeventos liga o servico de notificacao a fila: recebe o notificacao.solicitada
// e responde ao broker conforme a tabela de docs/contratos/eventos.md.
package mensageriaeventos

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/notificacao/internal/dominio"
)

const (
	// FilaPedidosNotificacao e a fila consumida pelo servico (infra/mensageria/definicoes.json).
	FilaPedidosNotificacao = "notificacao.pedidos"
	// CreditosConsumo: um e-mail por vez; para enviar mais ao mesmo tempo, mais replicas.
	CreditosConsumo = 1
	// tempoMaximoTratamento limita o envio e o registro juntos, para um banco travado nao prender
	// a fila. Precisa ser maior que o tempo maximo do SMTP: se acabasse logo depois do envio, o
	// registro falharia e o e-mail sairia de novo.
	tempoMaximoTratamento = 30 * time.Second
)

type notificadorVideos interface {
	Executar(contexto context.Context, notificacao dominio.Notificacao) (enviada bool, erro error)
}

type TratadorPedidosNotificacao struct {
	notificador notificadorVideos
	registrador *slog.Logger
}

func NovoTratadorPedidosNotificacao(notificador notificadorVideos, registrador *slog.Logger) *TratadorPedidosNotificacao {
	return &TratadorPedidosNotificacao{notificador: notificador, registrador: registrador}
}

// Tratar aceita tambem o pedido repetido: o e-mail daquele video ja saiu.
func (tratador *TratadorPedidosNotificacao) Tratar(contexto context.Context, entrega mensageria.Entrega) mensageria.Resposta {
	notificacao, erro := lerNotificacao(entrega.Corpo)
	if erro != nil {
		tratador.registrador.Warn("mensagem invalida descartada", "tentativa", entrega.NumeroTentativa, "erro", erro)
		return mensageria.Descartar
	}
	registrador := tratador.registrador.With("idVideo", notificacao.IdentificadorVideo, "tentativa", entrega.NumeroTentativa)
	contextoLimitado, cancelar := context.WithTimeout(contexto, tempoMaximoTratamento)
	defer cancelar()
	enviada, erro := tratador.notificador.Executar(contextoLimitado, notificacao)
	switch {
	case errors.Is(erro, dominio.ErroNotificacaoInvalida):
		registrador.Warn("pedido de notificacao invalido descartado", "erro", erro)
		return mensageria.Descartar
	case erro != nil:
		registrador.Warn("falha ao notificar; a mensagem sera repetida", "erro", erro)
		return mensageria.RepetirComFalha
	case enviada:
		registrador.Info("notificacao enviada", "status", notificacao.Status)
	default:
		registrador.Info("video ja notificado; pedido repetido ignorado")
	}
	return mensageria.Aceitar
}

func lerNotificacao(corpo []byte) (dominio.Notificacao, error) {
	envelope, erro := eventos.Decodificar(corpo)
	if erro != nil {
		return dominio.Notificacao{}, erro
	}
	if envelope.Tipo != eventos.TipoNotificacaoSolicitada {
		return dominio.Notificacao{}, fmt.Errorf("%w: tipo %s inesperado nesta fila", eventos.ErroEnvelopeInvalido, envelope.Tipo)
	}
	var solicitada eventos.NotificacaoSolicitada
	if erro := envelope.LerDados(&solicitada); erro != nil {
		return dominio.Notificacao{}, erro
	}
	// O pedido gravado antes de existir o aviso de conclusao nao tem status: so havia aviso de erro.
	status := cmp.Or(solicitada.Status, dominio.StatusErro)
	return dominio.Notificacao{
		IdentificadorVideo: solicitada.IdentificadorVideo,
		EmailDestinatario:  solicitada.Email,
		NomeUsuario:        solicitada.NomeUsuario,
		NomeArquivo:        solicitada.NomeArquivo,
		Status:             status,
		QuantidadeFrames:   solicitada.QuantidadeFrames,
		DisponivelAte:      solicitada.DisponivelAte,
		MensagemErro:       solicitada.Mensagem,
	}, nil
}
