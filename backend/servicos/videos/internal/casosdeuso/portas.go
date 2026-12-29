// Package casosdeuso orquestra o envio, a listagem, a atualizacao de status, o download e a
// retencao dos videos. As portas abaixo sao implementadas pelos adaptadores (banco, cache,
// armazenamento, fila e assinatura do link).
package casosdeuso

import (
	"context"
	"errors"
	"io"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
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
	// RegistrarRecebido grava o video e o evento na mesma transacao; devolve dominio.ErroEnvioRepetido,
	// sem gravar nada, se o dono ja tem um video com o mesmo codigo de envio.
	RegistrarRecebido(contexto context.Context, video dominio.Video, evento EventoSaida) error
	// BuscarPorCodigoEnvio devolve dominio.ErroVideoNaoEncontrado se o usuario nao tem video com o codigo.
	BuscarPorCodigoEnvio(contexto context.Context, identificadorUsuario uuid.UUID, codigoEnvio uuid.UUID) (dominio.Video, error)
	// ListarDoUsuario devolve do mais recente para o mais antigo.
	ListarDoUsuario(contexto context.Context, identificadorUsuario uuid.UUID) ([]dominio.Video, error)
	// AlterarVideo trava o video ate o fim da alteracao, para eventos simultaneos do mesmo video
	// nao se atropelarem; devolve dominio.ErroVideoNaoEncontrado se ele nao existe.
	AlterarVideo(contexto context.Context, identificadorVideo uuid.UUID, alterar AlteracaoVideo) error
	// BuscarPorIdentificador devolve dominio.ErroVideoNaoEncontrado se o video nao existe.
	BuscarPorIdentificador(contexto context.Context, identificadorVideo uuid.UUID) (dominio.Video, error)
}

// ConsultasRetencao encontra o que a limpeza periodica precisa apagar (RL15, ADR 0013). Cada lista
// vem em lotes, para um ciclo nao ficar longo demais.
type ConsultasRetencao interface {
	// ListarRetencaoVencida devolve os videos finalizados ate a data, ainda nao expirados.
	ListarRetencaoVencida(contexto context.Context, finalizadosAte time.Time, limite int) ([]dominio.Video, error)
	// ListarOriginaisPendentes devolve os CONCLUIDO cujo original ainda nao foi apagado.
	ListarOriginaisPendentes(contexto context.Context, limite int) ([]dominio.Video, error)
	// FiltrarInexistentes devolve, dos identificadores recebidos, os que nao tem video no banco.
	FiltrarInexistentes(contexto context.Context, identificadores []uuid.UUID) ([]uuid.UUID, error)
	// ApagarEventosPublicadosAntesDe limpa a outbox, para a tabela nao crescer sem limite.
	ApagarEventosPublicadosAntesDe(contexto context.Context, limite time.Time) (int64, error)
}

// TravaExclusiva deixa uma unica replica executar a acao por vez; as outras pulam o ciclo e
// devolvem executou igual a false.
type TravaExclusiva interface {
	ExecutarComExclusividade(contexto context.Context, acao func(contexto context.Context) error) (executou bool, erro error)
}

type ArmazenamentoObjetos interface {
	// GravarObjeto envia o conteudo em streaming, sem conhecer o tamanho antes, e devolve
	// quantos bytes foram gravados.
	GravarObjeto(contexto context.Context, chave string, conteudo io.Reader) (int64, error)
	// ApagarObjeto nao falha se o objeto ja nao existe.
	ApagarObjeto(contexto context.Context, chave string) error
	// AbrirObjeto devolve ErroObjetoInexistente se nao ha objeto com a chave.
	AbrirObjeto(contexto context.Context, chave string) (ObjetoAberto, error)
	// ListarChavesAntigas devolve as chaves do prefixo modificadas antes da data.
	ListarChavesAntigas(contexto context.Context, prefixo string, modificadasAntesDe time.Time) ([]string, error)
}

var ErroObjetoInexistente = errors.New("o objeto nao existe no armazenamento")

// ObjetoAberto e lido em streaming; quem o recebe precisa fechar o conteudo.
type ObjetoAberto struct {
	Conteudo     io.ReadCloser
	TamanhoBytes int64
}

// ErroLinkInvalido cobre o token de download adulterado, de outro video ou vencido.
var ErroLinkInvalido = errors.New("link de download invalido ou expirado")

// AssinadorLinkDownload assina o link de um unico video com prazo de validade (ADR 0009).
type AssinadorLinkDownload interface {
	Assinar(identificadorVideo uuid.UUID, expiraEm time.Time) string
	// Verificar devolve ErroLinkInvalido se o token nao e deste video ou ja venceu.
	Verificar(identificadorVideo uuid.UUID, token string, agora time.Time) error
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
