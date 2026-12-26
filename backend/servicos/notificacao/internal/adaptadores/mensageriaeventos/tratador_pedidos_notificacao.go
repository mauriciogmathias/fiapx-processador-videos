// Package mensageriaeventos liga o servico de notificacao a fila: recebe os pedidos de
// e-mail e responde ao broker conforme a tabela de docs/contratos/eventos.md.
package mensageriaeventos

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/dominio"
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
	// caminhoPaginaVideos e a tela Meus videos (frontend/pagina/scripts/principal.js).
	caminhoPaginaVideos = "/#/videos"
)

type enviadorNotificacoes interface {
	Executar(contexto context.Context, notificacao dominio.Notificacao) (enviada bool, erro error)
}

type TratadorPedidosNotificacao struct {
	notificador      enviadorNotificacoes
	linkPaginaVideos string
	metricas         *MetricasNotificacao
	registrador      *slog.Logger
}

func NovoTratadorPedidosNotificacao(notificador enviadorNotificacoes, enderecoPublico string, metricasNotificacao *MetricasNotificacao, registrador *slog.Logger) *TratadorPedidosNotificacao {
	return &TratadorPedidosNotificacao{notificador: notificador, linkPaginaVideos: enderecoPublico + caminhoPaginaVideos, metricas: metricasNotificacao, registrador: registrador}
}

// Tratar aceita tambem o pedido repetido: o e-mail dele ja saiu.
func (tratador *TratadorPedidosNotificacao) Tratar(contexto context.Context, entrega mensageria.Entrega) mensageria.Resposta {
	tipo, notificacao, erro := tratador.lerNotificacao(entrega.Corpo)
	if erro != nil {
		tratador.registrador.WarnContext(contexto, "mensagem invalida descartada", "tentativa", entrega.NumeroTentativa, "erro", erro)
		return mensageria.Descartar
	}
	identificadorNotificacao := notificacao.MontarEmail().Identificador
	rastreamento.AnotarTrechoAtual(contexto, rastreamento.Atributos{"idNotificacao": identificadorNotificacao.String()})
	registrador := tratador.registrador.With("tipo", tipo, "idNotificacao", identificadorNotificacao, "tentativa", entrega.NumeroTentativa)
	contextoLimitado, cancelar := context.WithTimeout(contexto, tempoMaximoTratamento)
	defer cancelar()
	enviada, erro := tratador.notificador.Executar(contextoLimitado, notificacao)
	switch {
	case errors.Is(erro, dominio.ErroNotificacaoInvalida):
		tratador.metricas.registrar(tipo, resultadoInvalida)
		registrador.WarnContext(contexto, "pedido de notificacao invalido descartado", "erro", erro)
		return mensageria.Descartar
	case erro != nil:
		tratador.metricas.registrar(tipo, resultadoFalhaTemporaria)
		registrador.WarnContext(contexto, "falha ao notificar; a mensagem sera repetida", "erro", erro)
		return mensageria.RepetirComFalha
	case enviada:
		tratador.metricas.registrar(tipo, resultadoEnviada)
		registrador.InfoContext(contexto, "notificacao enviada")
	default:
		tratador.metricas.registrar(tipo, resultadoRepetida)
		registrador.InfoContext(contexto, "notificacao ja enviada; pedido repetido ignorado")
	}
	return mensageria.Aceitar
}

func (tratador *TratadorPedidosNotificacao) lerNotificacao(corpo []byte) (tipo string, notificacao dominio.Notificacao, erro error) {
	envelope, erro := eventos.Decodificar(corpo)
	if erro != nil {
		return "", nil, erro
	}
	switch envelope.Tipo {
	case eventos.TipoNotificacaoSolicitada:
		notificacao, erro = lerNotificacaoVideo(envelope, tratador.linkPaginaVideos)
	case eventos.TipoSenhaNovaSolicitada:
		notificacao, erro = lerNotificacaoSenha(envelope)
	default:
		erro = fmt.Errorf("%w: tipo %s inesperado nesta fila", eventos.ErroEnvelopeInvalido, envelope.Tipo)
	}
	return envelope.Tipo, notificacao, erro
}

func lerNotificacaoVideo(envelope eventos.Envelope, linkPagina string) (dominio.Notificacao, error) {
	var solicitada eventos.NotificacaoSolicitada
	if erro := envelope.LerDados(&solicitada); erro != nil {
		return nil, erro
	}
	return dominio.NotificacaoVideo{
		IdentificadorVideo: solicitada.IdentificadorVideo,
		EmailDestinatario:  solicitada.Email,
		NomeUsuario:        solicitada.NomeUsuario,
		NomeArquivo:        solicitada.NomeArquivo,
		// O pedido gravado antes de existir o aviso de conclusao nao tem status: so havia aviso de erro.
		Status:           cmp.Or(solicitada.Status, dominio.StatusErro),
		QuantidadeFrames: solicitada.QuantidadeFrames,
		DisponivelAte:    solicitada.DisponivelAte,
		LinkPagina:       linkPagina,
		MensagemErro:     solicitada.Mensagem,
	}, nil
}

func lerNotificacaoSenha(envelope eventos.Envelope) (dominio.Notificacao, error) {
	var solicitada eventos.SenhaNovaSolicitada
	if erro := envelope.LerDados(&solicitada); erro != nil {
		return nil, erro
	}
	return dominio.NotificacaoSenha{
		IdentificadorPedido: solicitada.IdentificadorPedido,
		EmailDestinatario:   solicitada.Email,
		NomeUsuario:         solicitada.NomeUsuario,
		Link:                solicitada.Link,
		ExpiraEm:            solicitada.ExpiraEm,
	}, nil
}
