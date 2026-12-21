// Package casosdeuso orquestra o envio, a listagem e a atualizacao de status dos videos. As
// portas abaixo sao implementadas pelos adaptadores (banco, armazenamento e fila).
package casosdeuso

import (
	"context"
	"io"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/dominio"
)

// EventoSaida e um evento ja codificado, gravado na outbox na mesma transacao da mudanca que o
// gerou e publicado depois (padrao outbox, RF05).
type EventoSaida struct {
	IdentificadorEvento uuid.UUID
	ChaveRoteamento     string
	Conteudo            []byte
}

// AlteracaoVideo recebe o video travado para alteracao e diz se ele mudou e quais eventos
// publicar. Sem mudanca, nada e gravado.
type AlteracaoVideo func(video *dominio.Video) (alterado bool, eventosGerados []EventoSaida, erro error)

type RepositorioVideos interface {
	// RegistrarRecebido grava o video e o evento na mesma transacao.
	RegistrarRecebido(contexto context.Context, video dominio.Video, evento EventoSaida) error
	// ListarDoUsuario devolve do mais recente para o mais antigo.
	ListarDoUsuario(contexto context.Context, identificadorUsuario uuid.UUID) ([]dominio.Video, error)
	// AlterarVideo trava o video ate o fim da alteracao, para eventos simultaneos do mesmo video
	// nao se atropelarem; devolve dominio.ErroVideoNaoEncontrado se ele nao existe.
	AlterarVideo(contexto context.Context, identificadorVideo uuid.UUID, alterar AlteracaoVideo) error
}

type ArmazenamentoObjetos interface {
	// GravarObjeto envia o conteudo em streaming, sem conhecer o tamanho antes, e devolve
	// quantos bytes foram gravados.
	GravarObjeto(contexto context.Context, chave string, conteudo io.Reader) (int64, error)
	ApagarObjeto(contexto context.Context, chave string) error
}

// RepositorioOutbox entrega os eventos pendentes ao publicador, em ordem de criacao, e marca como
// publicados so os que o broker aceitou. Para no primeiro evento recusado, que fica pendente com
// os seguintes, e devolve quantos publicou antes dele junto com o erro.
type RepositorioOutbox interface {
	PublicarPendentes(contexto context.Context, limite int, publicar func(contexto context.Context, evento EventoSaida) error) (int, error)
}

// PublicadorEventos so devolve nil quando o broker aceitou o evento.
type PublicadorEventos interface {
	Publicar(contexto context.Context, evento EventoSaida) error
}
