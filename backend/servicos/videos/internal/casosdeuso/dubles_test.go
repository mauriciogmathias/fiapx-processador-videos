package casosdeuso

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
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
	erroBusca           error
	// erroAlteracao falha as alteracoes a partir da alteracao de numero alteracoesAntesDoErro + 1.
	erroAlteracao         error
	alteracoesAntesDoErro int
	quantidadeAlteracoes  int
}

func novoRepositorioVideosEmMemoria() *repositorioVideosEmMemoria {
	return &repositorioVideosEmMemoria{videos: map[uuid.UUID]dominio.Video{}}
}

func (repositorio *repositorioVideosEmMemoria) RegistrarRecebido(contexto context.Context, video dominio.Video, evento EventoSaida) error {
	if erro := errors.Join(contexto.Err(), repositorio.erroRegistro); erro != nil {
		return erro
	}
	if _, erro := repositorio.BuscarPorCodigoEnvio(contexto, video.Dono.IdentificadorUsuario, video.CodigoEnvio); erro == nil {
		return dominio.ErroEnvioRepetido
	}
	repositorio.videos[video.Identificador] = video
	repositorio.eventosGravados = append(repositorio.eventosGravados, evento)
	repositorio.quantidadeGravacoes++
	return nil
}

func (repositorio *repositorioVideosEmMemoria) BuscarPorCodigoEnvio(contexto context.Context, identificadorUsuario uuid.UUID, codigoEnvio uuid.UUID) (dominio.Video, error) {
	for _, video := range repositorio.videos {
		if codigoEnvio != (uuid.UUID{}) && video.CodigoEnvio == codigoEnvio && video.Dono.IdentificadorUsuario == identificadorUsuario {
			return video, nil
		}
	}
	return dominio.Video{}, dominio.ErroVideoNaoEncontrado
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
	repositorio.quantidadeAlteracoes++
	if repositorio.erroAlteracao != nil && repositorio.quantidadeAlteracoes > repositorio.alteracoesAntesDoErro {
		return repositorio.erroAlteracao
	}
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

func (repositorio *repositorioVideosEmMemoria) BuscarPorIdentificador(contexto context.Context, identificadorVideo uuid.UUID) (dominio.Video, error) {
	if repositorio.erroBusca != nil {
		return dominio.Video{}, repositorio.erroBusca
	}
	video, existe := repositorio.videos[identificadorVideo]
	if !existe {
		return dominio.Video{}, dominio.ErroVideoNaoEncontrado
	}
	return video, nil
}

// armazenamentoEmMemoria guarda o conteudo lido, como o envio em streaming faria.
type armazenamentoEmMemoria struct {
	objetos          map[string][]byte
	chavesApagadas   []string
	erroGravacao     error
	erroRemocao      error
	chamadasGravacao int
	// chavesFalhaRemocao falham so na remocao dessas chaves.
	chavesFalhaRemocao map[string]bool
	erroAbertura       error
	chavesAntigas      []string
	erroListagem       error
	prefixoListado     string
	limiteListagem     time.Time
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
	if armazenamento.chavesFalhaRemocao[chave] {
		return fmt.Errorf("remover %s: armazenamento indisponivel", chave)
	}
	delete(armazenamento.objetos, chave)
	return nil
}

func (armazenamento *armazenamentoEmMemoria) AbrirObjeto(contexto context.Context, chave string) (ObjetoAberto, error) {
	if armazenamento.erroAbertura != nil {
		return ObjetoAberto{}, armazenamento.erroAbertura
	}
	conteudo, existe := armazenamento.objetos[chave]
	if !existe {
		return ObjetoAberto{}, ErroObjetoInexistente
	}
	return ObjetoAberto{Conteudo: io.NopCloser(bytes.NewReader(conteudo)), TamanhoBytes: int64(len(conteudo))}, nil
}

func (armazenamento *armazenamentoEmMemoria) ListarChavesAntigas(contexto context.Context, prefixo string, modificadasAntesDe time.Time) ([]string, error) {
	armazenamento.prefixoListado, armazenamento.limiteListagem = prefixo, modificadasAntesDe
	return armazenamento.chavesAntigas, armazenamento.erroListagem
}

// consultasRetencaoEmMemoria responde a partir dos videos do repositorio em memoria, com as
// mesmas regras das consultas do banco.
type consultasRetencaoEmMemoria struct {
	repositorio           *repositorioVideosEmMemoria
	erroListagemVencidos  error
	erroListagemPendentes error
	erroFiltro            error
	// lotesComFalhaNoFiltro diz quantas conferencias, a partir da primeira, falham com erroFiltro.
	lotesComFalhaNoFiltro int
	limiteOutboxRecebido  time.Time
	eventosOutboxApagados int64
	erroLimpezaOutbox     error
}

func (consultas *consultasRetencaoEmMemoria) filtrarVideos(limite int, incluir func(video dominio.Video) bool) []dominio.Video {
	var selecionados []dominio.Video
	for _, video := range consultas.repositorio.videos {
		if incluir(video) {
			selecionados = append(selecionados, video)
		}
	}
	slices.SortFunc(selecionados, func(primeiro, segundo dominio.Video) int {
		return strings.Compare(primeiro.Identificador.String(), segundo.Identificador.String())
	})
	return selecionados[:min(limite, len(selecionados))]
}

func (consultas *consultasRetencaoEmMemoria) ListarRetencaoVencida(contexto context.Context, finalizadosAte time.Time, limite int) ([]dominio.Video, error) {
	return consultas.filtrarVideos(limite, func(video dominio.Video) bool {
		return !video.FinalizadoEm.IsZero() && !video.ArquivosExpirados() && !video.FinalizadoEm.After(finalizadosAte)
	}), consultas.erroListagemVencidos
}

func (consultas *consultasRetencaoEmMemoria) ListarOriginaisPendentes(contexto context.Context, limite int) ([]dominio.Video, error) {
	return consultas.filtrarVideos(limite, originalPendente), consultas.erroListagemPendentes
}

// originalPendente e a regra da consulta de originais pendentes: CONCLUIDO, nao expirado e com o
// original ainda guardado.
func originalPendente(video dominio.Video) bool {
	return video.Status == dominio.StatusConcluido && video.VideoOriginalApagadoEm.IsZero() && !video.ArquivosExpirados()
}

func (consultas *consultasRetencaoEmMemoria) FiltrarInexistentes(contexto context.Context, identificadores []uuid.UUID) ([]uuid.UUID, error) {
	if consultas.lotesComFalhaNoFiltro > 0 {
		consultas.lotesComFalhaNoFiltro--
		return nil, consultas.erroFiltro
	}
	var inexistentes []uuid.UUID
	for _, identificador := range identificadores {
		if _, existe := consultas.repositorio.videos[identificador]; !existe {
			inexistentes = append(inexistentes, identificador)
		}
	}
	return inexistentes, nil
}

func (consultas *consultasRetencaoEmMemoria) ApagarEventosPublicadosAntesDe(contexto context.Context, limite time.Time) (int64, error) {
	consultas.limiteOutboxRecebido = limite
	return consultas.eventosOutboxApagados, consultas.erroLimpezaOutbox
}

// travaEmMemoria imita o advisory lock: ocupada, a acao nao roda.
type travaEmMemoria struct {
	ocupada bool
}

func (trava *travaEmMemoria) ExecutarComExclusividade(contexto context.Context, acao func(contexto context.Context) error) (bool, error) {
	if trava.ocupada {
		return false, nil
	}
	return true, acao(contexto)
}

// assinadorEmMemoria monta um token legivel com o video e a expiracao, sem criptografia: a
// assinatura de verdade e testada no adaptador.
type assinadorEmMemoria struct{}

func (assinadorEmMemoria) Assinar(identificadorVideo uuid.UUID, expiraEm time.Time) string {
	return identificadorVideo.String() + "|" + strconv.FormatInt(expiraEm.Unix(), 10)
}

func (assinador assinadorEmMemoria) Verificar(identificadorVideo uuid.UUID, token string, agora time.Time) error {
	_, expiraEmTexto, _ := strings.Cut(token, "|")
	expiraEmSegundos, erro := strconv.ParseInt(expiraEmTexto, 10, 64)
	if erro != nil || token != assinador.Assinar(identificadorVideo, time.Unix(expiraEmSegundos, 0)) || !agora.Before(time.Unix(expiraEmSegundos, 0)) {
		return ErroLinkInvalido
	}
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
