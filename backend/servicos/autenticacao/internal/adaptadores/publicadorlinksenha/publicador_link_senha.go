// Package publicadorlinksenha pede ao servico de notificacao, pela fila, o e-mail com o link para
// criar uma senha nova (RL20, docs/contratos/eventos.md).
package publicadorlinksenha

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

const (
	// O codigo vai depois do #, parte do endereco que o navegador nunca envia ao servidor: ele nao
	// aparece nos logs do nginx nem no cabecalho Referer.
	caminhoPaginaSenhaNova = "/#/nova-senha/"
	// Menor que o tempo maximo de escrita do servidor HTTP, para a resposta de erro ainda sair.
	tempoMaximoPublicacao = 5 * time.Second
)

type publicadorMensagens interface {
	Publicar(contexto context.Context, mensagem mensageria.Mensagem) error
}

type PublicadorLinkSenha struct {
	publicador      publicadorMensagens
	enderecoPublico string
	obterAgora      func() time.Time
}

// NovoPublicadorLinkSenha recebe o endereco da pagina pela configuracao: vindo da requisicao, quem
// pede poderia trocar o host e receber o codigo de outra pessoa.
func NovoPublicadorLinkSenha(publicador publicadorMensagens, enderecoPublico string, obterAgora func() time.Time) *PublicadorLinkSenha {
	return &PublicadorLinkSenha{publicador: publicador, enderecoPublico: enderecoPublico, obterAgora: obterAgora}
}

// PublicarLink nao usa outbox: ela guardaria o codigo em texto no banco. Se falhar, a pessoa pede
// outro link. A publicacao continua mesmo se a pessoa fechar a pagina, porque cancela-la no meio
// deixaria a conexao aberta no RabbitMQ.
func (publicadorLink *PublicadorLinkSenha) PublicarLink(contexto context.Context, usuario dominio.Usuario, codigo string, expiraEm time.Time) error {
	identificadorPedido := uuid.NewV7()
	corpo, erro := eventos.Codificar(identificadorPedido, eventos.TipoSenhaNovaSolicitada, publicadorLink.obterAgora(), eventos.SenhaNovaSolicitada{
		IdentificadorPedido: identificadorPedido,
		Email:               usuario.Email,
		NomeUsuario:         usuario.NomeUsuario,
		Link:                publicadorLink.enderecoPublico + caminhoPaginaSenhaNova + codigo,
		ExpiraEm:            expiraEm,
	})
	if erro != nil {
		return fmt.Errorf("montar o pedido do e-mail: %w", erro)
	}
	contextoLimitado, cancelar := context.WithTimeout(context.WithoutCancel(contexto), tempoMaximoPublicacao)
	defer cancelar()
	return publicadorLink.publicador.Publicar(contextoLimitado, mensageria.Mensagem{
		Identificador:   identificadorPedido.String(),
		ChaveRoteamento: eventos.TipoSenhaNovaSolicitada,
		Corpo:           corpo,
	})
}
