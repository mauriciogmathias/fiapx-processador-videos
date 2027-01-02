package cachelistagem

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const validadeTeste = time.Minute

var (
	momentoTeste = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	donoTeste    = dominio.Dono{IdentificadorUsuario: uuid.MustParse("0193f0d2-0000-7000-8000-000000000001"), NomeUsuario: "maria.silva", Email: "maria@exemplo.com"}
	// Listagem na versao inicial, antes de qualquer mudanca do usuario.
	chaveDono       = "videos:listagem:" + donoTeste.IdentificadorUsuario.String() + ":0"
	chaveVersaoDono = "videos:listagem:" + donoTeste.IdentificadorUsuario.String() + ":versao"
)

type cacheEmMemoria struct {
	valores             map[string][]byte
	validades           map[string]time.Duration
	chavesIncrementadas []string
	erroCache           error
	// erroListagem falha so a leitura e a gravacao das listagens, nao a da versao.
	erroListagem error
}

func novoCacheEmMemoria() *cacheEmMemoria {
	return &cacheEmMemoria{valores: map[string][]byte{}, validades: map[string]time.Duration{}}
}

func (cache *cacheEmMemoria) Ler(contexto context.Context, chave string) ([]byte, bool, error) {
	if cache.erroCache != nil {
		return nil, false, cache.erroCache
	}
	if cache.erroListagem != nil && chave != chaveVersaoDono {
		return nil, false, cache.erroListagem
	}
	valor, encontrado := cache.valores[chave]
	return valor, encontrado, nil
}

func (cache *cacheEmMemoria) Gravar(contexto context.Context, chave string, valor []byte, validade time.Duration) error {
	if cache.erroCache != nil {
		return cache.erroCache
	}
	if cache.erroListagem != nil {
		return cache.erroListagem
	}
	cache.valores[chave], cache.validades[chave] = valor, validade
	return nil
}

func (cache *cacheEmMemoria) Incrementar(contexto context.Context, chave string) (int64, error) {
	cache.chavesIncrementadas = append(cache.chavesIncrementadas, chave)
	if cache.erroCache != nil {
		return 0, cache.erroCache
	}
	valor, erro := strconv.ParseInt(string(cache.valores[chave]), 10, 64)
	if erro != nil && len(cache.valores[chave]) > 0 {
		return 0, erro
	}
	valor++
	cache.valores[chave] = []byte(strconv.FormatInt(valor, 10))
	return valor, nil
}

// repositorioEmMemoria conta as listagens, para o teste saber quando o banco foi consultado.
type repositorioEmMemoria struct {
	videos              map[uuid.UUID]dominio.Video
	quantidadeListagens int
	erroRepositorio     error
	// depoisDeLerListagem roda depois de a listagem ser lida do banco e antes de ela voltar,
	// para simular uma mudanca que chega no meio da consulta.
	depoisDeLerListagem func()
}

func (repositorio *repositorioEmMemoria) RegistrarRecebido(contexto context.Context, video dominio.Video, evento casosdeuso.EventoSaida) error {
	if repositorio.erroRepositorio != nil {
		return repositorio.erroRepositorio
	}
	repositorio.videos[video.Identificador] = video
	return nil
}

func (repositorio *repositorioEmMemoria) BuscarPorCodigoEnvio(contexto context.Context, identificadorUsuario uuid.UUID, codigoEnvio uuid.UUID) (dominio.Video, error) {
	for _, video := range repositorio.videos {
		if video.CodigoEnvio == codigoEnvio && video.Dono.IdentificadorUsuario == identificadorUsuario {
			return video, nil
		}
	}
	return dominio.Video{}, dominio.ErroVideoNaoEncontrado
}

func (repositorio *repositorioEmMemoria) ListarDoUsuario(contexto context.Context, identificadorUsuario uuid.UUID) ([]dominio.Video, error) {
	repositorio.quantidadeListagens++
	if repositorio.erroRepositorio != nil {
		return nil, repositorio.erroRepositorio
	}
	var videos []dominio.Video
	for _, video := range repositorio.videos {
		if video.Dono.IdentificadorUsuario == identificadorUsuario {
			videos = append(videos, video)
		}
	}
	if repositorio.depoisDeLerListagem != nil {
		mudanca := repositorio.depoisDeLerListagem
		repositorio.depoisDeLerListagem = nil
		mudanca()
	}
	return videos, nil
}

func (repositorio *repositorioEmMemoria) AlterarVideo(contexto context.Context, identificadorVideo uuid.UUID, alterar casosdeuso.AlteracaoVideo) error {
	video, existe := repositorio.videos[identificadorVideo]
	if !existe {
		return dominio.ErroVideoNaoEncontrado
	}
	alterado, _, erro := alterar(&video)
	if erro != nil || !alterado {
		return erro
	}
	if repositorio.erroRepositorio != nil {
		return repositorio.erroRepositorio
	}
	repositorio.videos[identificadorVideo] = video
	return nil
}

func (repositorio *repositorioEmMemoria) BuscarPorIdentificador(contexto context.Context, identificadorVideo uuid.UUID) (dominio.Video, error) {
	video, existe := repositorio.videos[identificadorVideo]
	if !existe {
		return dominio.Video{}, dominio.ErroVideoNaoEncontrado
	}
	return video, nil
}

type cenarioCache struct {
	repositorio *repositorioEmMemoria
	cache       *cacheEmMemoria
	comCache    *RepositorioComCache
	video       dominio.Video
}

// novoCenarioCache guarda um video CONCLUIDO, com todos os campos preenchidos, para a ida e volta
// pelo cache conferir cada um.
func novoCenarioCache(t *testing.T) cenarioCache {
	t.Helper()
	video := dominio.NovoVideoRecebido(uuid.NewV7(), donoTeste, "aula 01.mp4", 1024, "videos/x.mp4", momentoTeste)
	if _, erro := video.MarcarConcluido("zips/x.zip", 245, momentoTeste.Add(time.Minute)); erro != nil {
		t.Fatal(erro)
	}
	video.MarcarVideoOriginalApagado(momentoTeste.Add(2 * time.Minute))
	repositorio := &repositorioEmMemoria{videos: map[uuid.UUID]dominio.Video{video.Identificador: video}}
	cache := novoCacheEmMemoria()
	registrador := slog.New(slog.NewTextHandler(io.Discard, nil))
	return cenarioCache{repositorio: repositorio, cache: cache, comCache: NovoRepositorioComCache(repositorio, cache, validadeTeste, registrador), video: video}
}

func TestListarComCache(t *testing.T) {
	contexto := context.Background()

	t.Run("deve ler do banco na primeira vez e do cache nas seguintes, com todos os campos", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		for range 2 {
			videos, erro := cenario.comCache.ListarDoUsuario(contexto, donoTeste.IdentificadorUsuario)
			if erro != nil || len(videos) != 1 || !reflect.DeepEqual(videos[0], cenario.video) {
				t.Fatalf("videos=%+v erro=%v", videos, erro)
			}
		}
		if cenario.repositorio.quantidadeListagens != 1 || cenario.cache.validades[chaveDono] != validadeTeste {
			t.Fatalf("listagens no banco=%d validade=%v", cenario.repositorio.quantidadeListagens, cenario.cache.validades[chaveDono])
		}
	})

	t.Run("deve guardar no cache tambem a listagem vazia", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		outroUsuario := uuid.NewV7()
		for range 2 {
			if videos, erro := cenario.comCache.ListarDoUsuario(contexto, outroUsuario); erro != nil || len(videos) != 0 {
				t.Fatalf("videos=%+v erro=%v", videos, erro)
			}
		}
		if cenario.repositorio.quantidadeListagens != 1 {
			t.Fatalf("esperava uma listagem no banco, recebeu %d", cenario.repositorio.quantidadeListagens)
		}
	})

	t.Run("nao deve servir a listagem lida antes de uma mudanca que chegou no meio da consulta", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		cenario.repositorio.depoisDeLerListagem = func() {
			erro := cenario.comCache.AlterarVideo(contexto, cenario.video.Identificador, func(video *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
				return video.MarcarArquivosExpirados(momentoTeste.Add(time.Hour)), nil, nil
			})
			if erro != nil {
				t.Fatalf("alterar no meio da consulta: %v", erro)
			}
		}
		if _, erro := cenario.comCache.ListarDoUsuario(contexto, donoTeste.IdentificadorUsuario); erro != nil {
			t.Fatal(erro)
		}
		videos, erro := cenario.comCache.ListarDoUsuario(contexto, donoTeste.IdentificadorUsuario)
		if erro != nil || len(videos) != 1 || !videos[0].ArquivosExpirados() {
			t.Fatalf("a segunda consulta devia trazer a mudanca: %+v erro=%v", videos, erro)
		}
	})

	t.Run("deve ler do banco quando o redis esta fora do ar", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		cenario.cache.erroCache = errors.New("redis fora do ar")
		for range 2 {
			if videos, erro := cenario.comCache.ListarDoUsuario(contexto, donoTeste.IdentificadorUsuario); erro != nil || len(videos) != 1 {
				t.Fatalf("videos=%+v erro=%v", videos, erro)
			}
		}
		if cenario.repositorio.quantidadeListagens != 2 {
			t.Fatalf("esperava duas listagens no banco, recebeu %d", cenario.repositorio.quantidadeListagens)
		}
	})

	t.Run("deve ler do banco quando o redis falha depois de ler a versao", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		cenario.cache.erroListagem = errors.New("redis caiu no meio")
		if videos, erro := cenario.comCache.ListarDoUsuario(contexto, donoTeste.IdentificadorUsuario); erro != nil || len(videos) != 1 || len(cenario.cache.valores) != 0 {
			t.Fatalf("videos=%+v erro=%v cache=%v", videos, erro, cenario.cache.valores)
		}
	})

	t.Run("deve ignorar o conteudo invalido no cache e ler do banco", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		cenario.cache.valores[chaveDono] = []byte("nao e json")
		if videos, erro := cenario.comCache.ListarDoUsuario(contexto, donoTeste.IdentificadorUsuario); erro != nil || len(videos) != 1 || cenario.repositorio.quantidadeListagens != 1 {
			t.Fatalf("videos=%+v erro=%v listagens=%d", videos, erro, cenario.repositorio.quantidadeListagens)
		}
	})

	t.Run("deve devolver a falha do banco sem gravar no cache", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		cenario.repositorio.erroRepositorio = errors.New("banco fora do ar")
		if _, erro := cenario.comCache.ListarDoUsuario(contexto, donoTeste.IdentificadorUsuario); !errors.Is(erro, cenario.repositorio.erroRepositorio) || len(cenario.cache.valores) != 0 {
			t.Fatalf("erro=%v cache=%v", erro, cenario.cache.valores)
		}
	})
}

func TestInvalidarCache(t *testing.T) {
	contexto := context.Background()
	preencherCache := func(t *testing.T, cenario cenarioCache) {
		t.Helper()
		if _, erro := cenario.comCache.ListarDoUsuario(contexto, donoTeste.IdentificadorUsuario); erro != nil {
			t.Fatal(erro)
		}
	}

	t.Run("deve invalidar a listagem do dono ao registrar um video", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		preencherCache(t, cenario)
		novoVideo := dominio.NovoVideoRecebido(uuid.NewV7(), donoTeste, "b.mp4", 1, "videos/b.mp4", momentoTeste)
		if erro := cenario.comCache.RegistrarRecebido(contexto, novoVideo, casosdeuso.EventoSaida{}); erro != nil {
			t.Fatal(erro)
		}
		if videos, _ := cenario.comCache.ListarDoUsuario(contexto, donoTeste.IdentificadorUsuario); len(videos) != 2 {
			t.Fatalf("a listagem devia trazer o video novo: %d videos", len(videos))
		}
	})

	t.Run("nao deve invalidar quando o registro falha", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		cenario.repositorio.erroRepositorio = errors.New("banco fora do ar")
		if erro := cenario.comCache.RegistrarRecebido(contexto, cenario.video, casosdeuso.EventoSaida{}); erro == nil || len(cenario.cache.chavesIncrementadas) != 0 {
			t.Fatalf("erro=%v incrementadas=%v", erro, cenario.cache.chavesIncrementadas)
		}
	})

	t.Run("deve invalidar a listagem do dono quando a alteracao e gravada", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		preencherCache(t, cenario)
		erro := cenario.comCache.AlterarVideo(contexto, cenario.video.Identificador, func(video *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
			return video.MarcarArquivosExpirados(momentoTeste.Add(time.Hour)), nil, nil
		})
		if erro != nil {
			t.Fatal(erro)
		}
		if videos, _ := cenario.comCache.ListarDoUsuario(contexto, donoTeste.IdentificadorUsuario); len(videos) != 1 || !videos[0].ArquivosExpirados() {
			t.Fatalf("a listagem devia trazer a expiracao: %+v", videos)
		}
	})

	t.Run("nao deve invalidar quando a alteracao nao muda nada, falha ou nao e gravada", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		alteracoes := []casosdeuso.AlteracaoVideo{
			func(video *dominio.Video) (bool, []casosdeuso.EventoSaida, error) { return false, nil, nil },
			func(video *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
				return false, nil, dominio.ErroResultadoInvalido
			},
		}
		for _, alterar := range alteracoes {
			if erro := cenario.comCache.AlterarVideo(contexto, cenario.video.Identificador, alterar); erro != nil && !errors.Is(erro, dominio.ErroResultadoInvalido) {
				t.Fatal(erro)
			}
		}
		cenario.repositorio.erroRepositorio = errors.New("falha no commit")
		erro := cenario.comCache.AlterarVideo(contexto, cenario.video.Identificador, func(video *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
			return true, nil, nil
		})
		if erro == nil || len(cenario.cache.chavesIncrementadas) != 0 {
			t.Fatalf("erro=%v incrementadas=%v", erro, cenario.cache.chavesIncrementadas)
		}
	})

	t.Run("deve confirmar a gravacao mesmo quando o redis falha na invalidacao", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		cenario.cache.erroCache = errors.New("redis fora do ar")
		novoVideo := dominio.NovoVideoRecebido(uuid.NewV7(), donoTeste, "b.mp4", 1, "videos/b.mp4", momentoTeste)
		if erro := cenario.comCache.RegistrarRecebido(contexto, novoVideo, casosdeuso.EventoSaida{}); erro != nil || !slices.Equal(cenario.cache.chavesIncrementadas, []string{chaveVersaoDono}) {
			t.Fatalf("erro=%v incrementadas=%v", erro, cenario.cache.chavesIncrementadas)
		}
	})

	t.Run("deve repassar a busca por identificador", func(t *testing.T) {
		cenario := novoCenarioCache(t)
		if video, erro := cenario.comCache.BuscarPorIdentificador(contexto, cenario.video.Identificador); erro != nil || video.Identificador != cenario.video.Identificador {
			t.Fatalf("video=%+v erro=%v", video, erro)
		}
	})
}
