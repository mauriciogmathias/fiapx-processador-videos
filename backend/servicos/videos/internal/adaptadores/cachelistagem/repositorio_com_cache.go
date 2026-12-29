// Package cachelistagem guarda no Redis a listagem de videos de cada usuario, a consulta mais
// frequente por causa do polling da pagina (ADR 0011). O cache e opcional: se o Redis falhar, a
// listagem vem direto do PostgreSQL (RT01).
package cachelistagem

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

// Chaves de docs/contratos/modelo-de-dados.md: videos:listagem:<idUsuario>:versao guarda a versao
// atual, e videos:listagem:<idUsuario>:<versao> guarda a listagem daquela versao.
const (
	prefixoChave = "videos:listagem:"
	sufixoVersao = ":versao"
	// Sem a chave da versao, o usuario ainda nao teve nenhuma mudanca desde que o Redis subiu.
	versaoInicial = "0"
)

type clienteCache interface {
	Ler(contexto context.Context, chave string) (valor []byte, encontrado bool, erro error)
	Gravar(contexto context.Context, chave string, valor []byte, validade time.Duration) error
	Incrementar(contexto context.Context, chave string) (int64, error)
}

// RepositorioComCache decora o repositorio: le a listagem do cache e, depois de toda gravacao que
// muda os videos do dono, sobe a versao dele em vez de apagar a chave. Assim uma consulta que leu
// o banco antes da mudanca grava a listagem antiga na versao velha, que ninguem mais le; apagar a
// chave deixaria essa listagem antiga valendo ate o fim da validade.
type RepositorioComCache struct {
	repositorio casosdeuso.RepositorioVideos
	cache       clienteCache
	validade    time.Duration
	registrador *slog.Logger
}

func NovoRepositorioComCache(repositorio casosdeuso.RepositorioVideos, cache clienteCache, validade time.Duration, registrador *slog.Logger) *RepositorioComCache {
	return &RepositorioComCache{repositorio: repositorio, cache: cache, validade: validade, registrador: registrador}
}

func montarChaveVersao(identificadorUsuario uuid.UUID) string {
	return prefixoChave + identificadorUsuario.String() + sufixoVersao
}

func montarChaveListagem(identificadorUsuario uuid.UUID, versao string) string {
	return prefixoChave + identificadorUsuario.String() + ":" + versao
}

// ListarDoUsuario le a versao antes do banco: e isso que faz uma mudanca no meio da consulta
// cair numa versao nova.
func (repositorioComCache *RepositorioComCache) ListarDoUsuario(contexto context.Context, identificadorUsuario uuid.UUID) ([]dominio.Video, error) {
	versao, versaoLida := repositorioComCache.lerVersao(contexto, identificadorUsuario)
	if !versaoLida {
		return repositorioComCache.repositorio.ListarDoUsuario(contexto, identificadorUsuario)
	}
	chave := montarChaveListagem(identificadorUsuario, versao)
	if videos, encontrados := repositorioComCache.lerDoCache(contexto, chave); encontrados {
		return videos, nil
	}
	videos, erro := repositorioComCache.repositorio.ListarDoUsuario(contexto, identificadorUsuario)
	if erro != nil {
		return nil, erro
	}
	repositorioComCache.gravarNoCache(contexto, chave, videos)
	return videos, nil
}

func (repositorioComCache *RepositorioComCache) lerVersao(contexto context.Context, identificadorUsuario uuid.UUID) (string, bool) {
	versao, encontrada, erro := repositorioComCache.cache.Ler(contexto, montarChaveVersao(identificadorUsuario))
	if erro != nil {
		repositorioComCache.registrador.WarnContext(contexto, "cache da listagem indisponivel; lendo do banco", "erro", erro)
		return "", false
	}
	if !encontrada {
		return versaoInicial, true
	}
	return string(versao), true
}

func (repositorioComCache *RepositorioComCache) lerDoCache(contexto context.Context, chave string) ([]dominio.Video, bool) {
	conteudo, encontrado, erro := repositorioComCache.cache.Ler(contexto, chave)
	if erro != nil {
		repositorioComCache.registrador.WarnContext(contexto, "cache da listagem indisponivel; lendo do banco", "erro", erro)
		return nil, false
	}
	if !encontrado {
		return nil, false
	}
	var videos []dominio.Video
	if erro := json.Unmarshal(conteudo, &videos); erro != nil {
		repositorioComCache.registrador.WarnContext(contexto, "listagem invalida no cache; lendo do banco", "erro", erro)
		return nil, false
	}
	return videos, true
}

func (repositorioComCache *RepositorioComCache) gravarNoCache(contexto context.Context, chave string, videos []dominio.Video) {
	conteudo, erro := json.Marshal(videos)
	if erro != nil {
		repositorioComCache.registrador.WarnContext(contexto, "falha ao codificar a listagem para o cache", "erro", erro)
		return
	}
	if erro := repositorioComCache.cache.Gravar(contexto, chave, conteudo, repositorioComCache.validade); erro != nil {
		repositorioComCache.registrador.WarnContext(contexto, "falha ao gravar a listagem no cache", "erro", erro)
	}
}

func (repositorioComCache *RepositorioComCache) RegistrarRecebido(contexto context.Context, video dominio.Video, evento casosdeuso.EventoSaida) error {
	if erro := repositorioComCache.repositorio.RegistrarRecebido(contexto, video, evento); erro != nil {
		return erro
	}
	repositorioComCache.invalidar(contexto, video.Dono.IdentificadorUsuario)
	return nil
}

// AlterarVideo descobre o dono dentro da alteracao, com o video travado, e so invalida quando a
// alteracao foi gravada.
func (repositorioComCache *RepositorioComCache) AlterarVideo(contexto context.Context, identificadorVideo uuid.UUID, alterar casosdeuso.AlteracaoVideo) error {
	var donoAlterado uuid.UUID
	erro := repositorioComCache.repositorio.AlterarVideo(contexto, identificadorVideo, func(video *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
		alterado, eventosGerados, erro := alterar(video)
		if alterado && erro == nil {
			donoAlterado = video.Dono.IdentificadorUsuario
		}
		return alterado, eventosGerados, erro
	})
	if erro != nil {
		return erro
	}
	if donoAlterado != (uuid.UUID{}) {
		repositorioComCache.invalidar(contexto, donoAlterado)
	}
	return nil
}

func (repositorioComCache *RepositorioComCache) BuscarPorIdentificador(contexto context.Context, identificadorVideo uuid.UUID) (dominio.Video, error) {
	return repositorioComCache.repositorio.BuscarPorIdentificador(contexto, identificadorVideo)
}

func (repositorioComCache *RepositorioComCache) BuscarPorCodigoEnvio(contexto context.Context, identificadorUsuario uuid.UUID, codigoEnvio uuid.UUID) (dominio.Video, error) {
	return repositorioComCache.repositorio.BuscarPorCodigoEnvio(contexto, identificadorUsuario, codigoEnvio)
}

// invalidar nao falha a gravacao, que ja foi confirmada no banco: sem o Redis, a listagem antiga
// vale no maximo ate o fim da validade. A chave da versao nao expira: e um numero por usuario, e
// o Redis nao grava em disco.
func (repositorioComCache *RepositorioComCache) invalidar(contexto context.Context, identificadorUsuario uuid.UUID) {
	if _, erro := repositorioComCache.cache.Incrementar(contexto, montarChaveVersao(identificadorUsuario)); erro != nil {
		repositorioComCache.registrador.WarnContext(contexto, "falha ao invalidar o cache da listagem", "erro", erro)
	}
}
