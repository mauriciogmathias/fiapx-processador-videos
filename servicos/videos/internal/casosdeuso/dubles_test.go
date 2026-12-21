package casosdeuso

import (
	"context"
	"fmt"
	"io"
	"slices"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/videos/internal/dominio"
)

var momentoFixo = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

func obterMomentoFixo() time.Time {
	return momentoFixo
}

// repositorioVideosEmMemoria imita o repositorio: grava o video e os eventos juntos e so grava a
// alteracao quando ela muda o video.
type repositorioVideosEmMemoria struct {
	videos              map[uuid.UUID]dominio.Video
	eventosGravados     []EventoSaida
	quantidadeGravacoes int
	erroRegistro        error
}

func novoRepositorioVideosEmMemoria() *repositorioVideosEmMemoria {
	return &repositorioVideosEmMemoria{videos: map[uuid.UUID]dominio.Video{}}
}

func (repositorio *repositorioVideosEmMemoria) RegistrarRecebido(contexto context.Context, video dominio.Video, evento EventoSaida) error {
	if repositorio.erroRegistro != nil {
		return repositorio.erroRegistro
	}
	repositorio.videos[video.Identificador] = video
	repositorio.eventosGravados = append(repositorio.eventosGravados, evento)
	repositorio.quantidadeGravacoes++
	return nil
}

func (repositorio *repositorioVideosEmMemoria) ListarDoUsuario(contexto context.Context, identificadorUsuario uuid.UUID) ([]dominio.Video, error) {
	var videosDoUsuario []dominio.Video
	for _, video := range repositorio.videos {
		if video.Dono.IdentificadorUsuario == identificadorUsuario {
			videosDoUsuario = append(videosDoUsuario, video)
		}
	}
	return videosDoUsuario, nil
}

func (repositorio *repositorioVideosEmMemoria) AlterarVideo(contexto context.Context, identificadorVideo uuid.UUID, alterar AlteracaoVideo) error {
	video, existe := repositorio.videos[identificadorVideo]
	if !existe {
		return dominio.ErroVideoNaoEncontrado
	}
	alterado, eventosGerados, erro := alterar(&video)
	if erro != nil || !alterado {
		return erro
	}
	repositorio.videos[identificadorVideo] = video
	repositorio.eventosGravados = append(repositorio.eventosGravados, eventosGerados...)
	repositorio.quantidadeGravacoes++
	return nil
}

// armazenamentoEmMemoria guarda o conteudo lido, como o envio em streaming faria.
type armazenamentoEmMemoria struct {
	objetos          map[string][]byte
	chavesApagadas   []string
	erroGravacao     error
	erroRemocao      error
	chamadasGravacao int
}

func novoArmazenamentoEmMemoria() *armazenamentoEmMemoria {
	return &armazenamentoEmMemoria{objetos: map[string][]byte{}}
}

func (armazenamento *armazenamentoEmMemoria) GravarObjeto(contexto context.Context, chave string, conteudo io.Reader) (int64, error) {
	armazenamento.chamadasGravacao++
	if armazenamento.erroGravacao != nil {
		return 0, armazenamento.erroGravacao
	}
	conteudoLido, erro := io.ReadAll(conteudo)
	if erro != nil {
		// Embrulha sem %w, como um SDK pode fazer: o caso de uso nao pode depender do erro original.
		return 0, fmt.Errorf("envio interrompido: %v", erro)
	}
	armazenamento.objetos[chave] = conteudoLido
	return int64(len(conteudoLido)), nil
}

func (armazenamento *armazenamentoEmMemoria) ApagarObjeto(contexto context.Context, chave string) error {
	armazenamento.chavesApagadas = append(armazenamento.chavesApagadas, chave)
	if armazenamento.erroRemocao != nil {
		return armazenamento.erroRemocao
	}
	delete(armazenamento.objetos, chave)
	return nil
}

// repositorioOutboxEmMemoria publica na ordem e para no primeiro evento recusado, deixando-o
// pendente.
type repositorioOutboxEmMemoria struct {
	pendentes []EventoSaida
}

func (repositorio *repositorioOutboxEmMemoria) PublicarPendentes(contexto context.Context, limite int, publicar func(context.Context, EventoSaida) error) (int, error) {
	lote := repositorio.pendentes[:min(limite, len(repositorio.pendentes))]
	for indice, evento := range lote {
		if erro := publicar(contexto, evento); erro != nil {
			repositorio.pendentes = slices.Delete(repositorio.pendentes, 0, indice)
			return indice, erro
		}
	}
	repositorio.pendentes = slices.Delete(repositorio.pendentes, 0, len(lote))
	return len(lote), nil
}

type publicadorEmMemoria struct {
	publicados       []EventoSaida
	recusarAPartirDe int
	erroRecusa       error
}

func (publicador *publicadorEmMemoria) Publicar(contexto context.Context, evento EventoSaida) error {
	if publicador.erroRecusa != nil && len(publicador.publicados) >= publicador.recusarAPartirDe {
		return publicador.erroRecusa
	}
	publicador.publicados = append(publicador.publicados, evento)
	return nil
}
