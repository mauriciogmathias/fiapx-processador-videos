package repositoriopostgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/bancodedados/bancodetestes"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/migracoes"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento/rastreamentoteste"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
	migracoesvideos "github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/migracoes"
)

const (
	quantidadeAlteracoesConcorrentes = 8
	limiteLoteTeste                  = 10
	// Segura cada alteracao dentro da transacao: sem a trava da linha, as leituras se sobrepoem
	// e mais de uma ve o video ainda em RECEBIDO.
	esperaDentroDaTransacao = 50 * time.Millisecond
)

// O PostgreSQL guarda microssegundos: as datas dos testes ja nascem nessa precisao.
var momentoBaseTeste = time.Date(2026, 12, 20, 15, 0, 0, 123456000, time.UTC)

func abrirBancoMigrado(t *testing.T) *sql.DB {
	t.Helper()
	banco := bancodetestes.AbrirEmSchemaTemporario(t)
	migracoesLidas, erro := migracoes.LerMigracoes(migracoesvideos.Arquivos)
	if erro != nil {
		t.Fatalf("ler migracoes: %v", erro)
	}
	if erro := migracoes.AplicarMigracoes(context.Background(), banco, "videos-teste", migracoesLidas); erro != nil {
		t.Fatalf("aplicar migracoes: %v", erro)
	}
	return banco
}

func novoVideoTeste(dono dominio.Dono, recebidoEm time.Time) dominio.Video {
	identificador := uuid.NewV7()
	return dominio.NovoVideoRecebido(identificador, dono, "aula.mp4", 1024, dominio.MontarChaveObjetoVideo(identificador, ".mp4"), recebidoEm)
}

func novoVideoComCodigo(dono dominio.Dono, codigoEnvio uuid.UUID) dominio.Video {
	video := novoVideoTeste(dono, momentoBaseTeste)
	video.CodigoEnvio = codigoEnvio
	return video
}

func novoDonoTeste(nomeUsuario string) dominio.Dono {
	return dominio.Dono{IdentificadorUsuario: uuid.NewV7(), NomeUsuario: nomeUsuario, Email: nomeUsuario + "@exemplo.com"}
}

func novoEventoTeste(chaveRoteamento string) casosdeuso.EventoSaida {
	identificador := uuid.NewV7()
	return casosdeuso.EventoSaida{
		IdentificadorEvento: identificador,
		ChaveRoteamento:     chaveRoteamento,
		Conteudo:            fmt.Appendf(nil, `{"identificadorEvento": "%s"}`, identificador),
	}
}

func registrarVideo(t *testing.T, repositorio *RepositorioVideosPostgres, video dominio.Video) casosdeuso.EventoSaida {
	t.Helper()
	evento := novoEventoTeste("video.enviado")
	if erro := repositorio.RegistrarRecebido(context.Background(), video, evento); erro != nil {
		t.Fatalf("registrar video: %v", erro)
	}
	return evento
}

func listarVideos(t *testing.T, repositorio *RepositorioVideosPostgres, dono dominio.Dono) []dominio.Video {
	t.Helper()
	videos, erro := repositorio.ListarDoUsuario(context.Background(), dono.IdentificadorUsuario)
	if erro != nil {
		t.Fatalf("listar videos: %v", erro)
	}
	return videos
}

// publicarTodos esvazia a outbox e devolve as chaves de roteamento na ordem de publicacao.
func publicarTodos(t *testing.T, repositorioOutbox *RepositorioOutboxPostgres) []casosdeuso.EventoSaida {
	t.Helper()
	var publicados []casosdeuso.EventoSaida
	_, erro := repositorioOutbox.PublicarPendentes(context.Background(), limiteLoteTeste, func(contexto context.Context, evento casosdeuso.EventoSaida) error {
		publicados = append(publicados, evento)
		return nil
	})
	if erro != nil {
		t.Fatalf("publicar pendentes: %v", erro)
	}
	return publicados
}

func TestRepositorioVideosPostgres(t *testing.T) {
	banco := abrirBancoMigrado(t)
	repositorio := NovoRepositorioVideosPostgres(banco)
	repositorioOutbox := NovoRepositorioOutboxPostgres(banco)
	contexto := context.Background()

	t.Run("deve listar so os videos do usuario, do mais recente ao mais antigo, com todos os campos", func(t *testing.T) {
		dono, outroDono := novoDonoTeste("ana"), novoDonoTeste("bruno")
		videoAntigo := novoVideoTeste(dono, momentoBaseTeste)
		videoRecente := novoVideoTeste(dono, momentoBaseTeste.Add(time.Minute))
		registrarVideo(t, repositorio, videoAntigo)
		registrarVideo(t, repositorio, videoRecente)
		registrarVideo(t, repositorio, novoVideoTeste(outroDono, momentoBaseTeste))
		publicarTodos(t, repositorioOutbox)

		videos := listarVideos(t, repositorio, dono)
		if len(videos) != 2 || videos[0] != videoRecente || videos[1] != videoAntigo {
			t.Fatalf("listagem inesperada:\n%+v\nesperava:\n%+v\n%+v", videos, videoRecente, videoAntigo)
		}
	})

	t.Run("deve gravar o evento do envio na outbox junto com o video", func(t *testing.T) {
		evento := registrarVideo(t, repositorio, novoVideoTeste(novoDonoTeste("carla"), momentoBaseTeste))
		publicados := publicarTodos(t, repositorioOutbox)
		if len(publicados) != 1 || publicados[0].IdentificadorEvento != evento.IdentificadorEvento || publicados[0].ChaveRoteamento != "video.enviado" {
			t.Fatalf("outbox inesperada: %+v", publicados)
		}
	})

	t.Run("nao deve gravar o video quando o evento nao pode ser gravado", func(t *testing.T) {
		dono := novoDonoTeste("daniel")
		eventoRepetido := registrarVideo(t, repositorio, novoVideoTeste(dono, momentoBaseTeste))
		erro := repositorio.RegistrarRecebido(contexto, novoVideoTeste(dono, momentoBaseTeste.Add(time.Minute)), eventoRepetido)
		if erro == nil {
			t.Fatal("esperava erro com o identificador de evento repetido")
		}
		if videos := listarVideos(t, repositorio, dono); len(videos) != 1 {
			t.Fatalf("o segundo video nao devia ter sido gravado: %d videos", len(videos))
		}
		publicarTodos(t, repositorioOutbox)
	})

	t.Run("deve gravar uma unica vez envios repetidos ao mesmo tempo, com um so evento (RF05)", func(t *testing.T) {
		dono, codigoEnvio := novoDonoTeste("eva"), uuid.New()
		errosRegistro := make(chan error, quantidadeAlteracoesConcorrentes)
		var grupo sync.WaitGroup
		for range quantidadeAlteracoesConcorrentes {
			grupo.Go(func() {
				errosRegistro <- repositorio.RegistrarRecebido(contexto, novoVideoComCodigo(dono, codigoEnvio), novoEventoTeste("video.enviado"))
			})
		}
		grupo.Wait()
		close(errosRegistro)
		quantidadeGravados := 0
		for erro := range errosRegistro {
			if erro == nil {
				quantidadeGravados++
			} else if !errors.Is(erro, dominio.ErroEnvioRepetido) {
				t.Fatalf("esperava ErroEnvioRepetido, recebeu %v", erro)
			}
		}
		videos := listarVideos(t, repositorio, dono)
		if publicados := publicarTodos(t, repositorioOutbox); quantidadeGravados != 1 || len(videos) != 1 || len(publicados) != 1 {
			t.Fatalf("esperava 1 gravacao, 1 video e 1 evento, recebeu %d, %d e %d", quantidadeGravados, len(videos), len(publicados))
		}
		if encontrado, erro := repositorio.BuscarPorCodigoEnvio(contexto, dono.IdentificadorUsuario, codigoEnvio); erro != nil || encontrado != videos[0] {
			t.Fatalf("esperava o video do codigo, recebeu %+v (erro %v)", encontrado, erro)
		}
	})

	t.Run("nao deve misturar o mesmo codigo de envio de usuarios diferentes (RL03)", func(t *testing.T) {
		dono, outroDono, codigoEnvio := novoDonoTeste("fabio"), novoDonoTeste("gabi"), uuid.New()
		registrarVideo(t, repositorio, novoVideoComCodigo(dono, codigoEnvio))
		if _, erro := repositorio.BuscarPorCodigoEnvio(contexto, outroDono.IdentificadorUsuario, codigoEnvio); !errors.Is(erro, dominio.ErroVideoNaoEncontrado) {
			t.Fatalf("esperava ErroVideoNaoEncontrado, recebeu %v", erro)
		}
		registrarVideo(t, repositorio, novoVideoComCodigo(outroDono, codigoEnvio))
		publicarTodos(t, repositorioOutbox)
	})

	t.Run("deve devolver nil, e nao erro, para um usuario sem videos", func(t *testing.T) {
		if videos := listarVideos(t, repositorio, novoDonoTeste("sem-videos")); len(videos) != 0 {
			t.Fatalf("esperava lista vazia, recebeu %d", len(videos))
		}
	})
}

func TestAlterarVideo(t *testing.T) {
	banco := abrirBancoMigrado(t)
	repositorio := NovoRepositorioVideosPostgres(banco)
	repositorioOutbox := NovoRepositorioOutboxPostgres(banco)
	contexto := context.Background()

	t.Run("deve gravar a conclusao e os eventos gerados na mesma transacao", func(t *testing.T) {
		dono := novoDonoTeste("elisa")
		video := novoVideoTeste(dono, momentoBaseTeste)
		registrarVideo(t, repositorio, video)
		publicarTodos(t, repositorioOutbox)
		eventoGerado := novoEventoTeste("teste.gerado")
		erro := repositorio.AlterarVideo(contexto, video.Identificador, func(videoTravado *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
			alterado, erro := videoTravado.MarcarConcluido("zips/x.zip", 245, momentoBaseTeste.Add(time.Minute))
			return alterado, []casosdeuso.EventoSaida{eventoGerado}, erro
		})
		if erro != nil {
			t.Fatalf("alterar: %v", erro)
		}
		gravado := listarVideos(t, repositorio, dono)[0]
		if gravado.Status != dominio.StatusConcluido || gravado.ChaveObjetoZip != "zips/x.zip" || gravado.QuantidadeFrames != 245 ||
			!gravado.FinalizadoEm.Equal(momentoBaseTeste.Add(time.Minute)) || !gravado.AtualizadoEm.Equal(momentoBaseTeste.Add(time.Minute)) {
			t.Fatalf("video gravado inesperado: %+v", gravado)
		}
		if publicados := publicarTodos(t, repositorioOutbox); len(publicados) != 1 || publicados[0].IdentificadorEvento != eventoGerado.IdentificadorEvento {
			t.Fatalf("esperava o evento gerado na outbox: %+v", publicados)
		}
	})

	t.Run("deve gravar o motivo do erro", func(t *testing.T) {
		dono := novoDonoTeste("fabio")
		video := novoVideoTeste(dono, momentoBaseTeste)
		registrarVideo(t, repositorio, video)
		publicarTodos(t, repositorioOutbox)
		erro := repositorio.AlterarVideo(contexto, video.Identificador, func(videoTravado *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
			alterado, erro := videoTravado.MarcarErro(dominio.MotivoDuracaoExcedida, momentoBaseTeste.Add(time.Minute))
			return alterado, nil, erro
		})
		if gravado := listarVideos(t, repositorio, dono)[0]; erro != nil || gravado.Status != dominio.StatusErro || gravado.MotivoErro != dominio.MotivoDuracaoExcedida {
			t.Fatalf("erro=%v video=%+v", erro, gravado)
		}
	})

	t.Run("nao deve gravar nada quando a alteracao falha ou nao muda o video", func(t *testing.T) {
		dono := novoDonoTeste("gabi")
		video := novoVideoTeste(dono, momentoBaseTeste)
		registrarVideo(t, repositorio, video)
		publicarTodos(t, repositorioOutbox)
		erroAlteracao := errors.New("alteracao recusada")
		alteracoes := map[string]casosdeuso.AlteracaoVideo{
			"falha": func(videoTravado *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
				videoTravado.MarcarProcessando(momentoBaseTeste.Add(time.Minute))
				return true, []casosdeuso.EventoSaida{novoEventoTeste("teste.falha")}, erroAlteracao
			},
			"sem mudanca": func(videoTravado *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
				videoTravado.MarcarProcessando(momentoBaseTeste.Add(time.Minute))
				return false, []casosdeuso.EventoSaida{novoEventoTeste("teste.sem-mudanca")}, nil
			},
		}
		for nome, alterar := range alteracoes {
			erro := repositorio.AlterarVideo(contexto, video.Identificador, alterar)
			if nome == "falha" && !errors.Is(erro, erroAlteracao) {
				t.Fatalf("esperava o erro da alteracao, recebeu %v", erro)
			}
		}
		if gravado := listarVideos(t, repositorio, dono)[0]; gravado != video {
			t.Fatalf("o video nao devia mudar: %+v", gravado)
		}
		if publicados := publicarTodos(t, repositorioOutbox); len(publicados) != 0 {
			t.Fatalf("nenhum evento devia ir para a outbox: %+v", publicados)
		}
	})

	t.Run("deve devolver ErroVideoNaoEncontrado para um video inexistente", func(t *testing.T) {
		erro := repositorio.AlterarVideo(contexto, uuid.NewV7(), func(*dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
			t.Fatal("a alteracao nao devia rodar")
			return false, nil, nil
		})
		if !errors.Is(erro, dominio.ErroVideoNaoEncontrado) {
			t.Fatalf("esperava ErroVideoNaoEncontrado, recebeu %v", erro)
		}
	})

	t.Run("deve aplicar uma alteracao por vez no mesmo video, para o erro gerar uma unica notificacao", func(t *testing.T) {
		video := novoVideoTeste(novoDonoTeste("helena"), momentoBaseTeste)
		registrarVideo(t, repositorio, video)
		publicarTodos(t, repositorioOutbox)
		var grupo sync.WaitGroup
		var trava sync.Mutex
		quantidadeAlterados := 0
		for range quantidadeAlteracoesConcorrentes {
			grupo.Go(func() {
				erro := repositorio.AlterarVideo(contexto, video.Identificador, func(videoTravado *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
					time.Sleep(esperaDentroDaTransacao)
					alterado, erro := videoTravado.MarcarErro(dominio.MotivoFalhaProcessamento, momentoBaseTeste.Add(time.Minute))
					if alterado {
						trava.Lock()
						quantidadeAlterados++
						trava.Unlock()
					}
					return alterado, []casosdeuso.EventoSaida{novoEventoTeste("notificacao.solicitada")}, erro
				})
				if erro != nil {
					t.Errorf("alterar: %v", erro)
				}
			})
		}
		grupo.Wait()
		if publicados := publicarTodos(t, repositorioOutbox); quantidadeAlterados != 1 || len(publicados) != 1 {
			t.Fatalf("esperava uma unica transicao e notificacao: alterados=%d notificacoes=%d", quantidadeAlterados, len(publicados))
		}
	})
}

func TestRepositorioOutboxPostgres(t *testing.T) {
	banco := abrirBancoMigrado(t)
	repositorio := NovoRepositorioVideosPostgres(banco)
	repositorioOutbox := NovoRepositorioOutboxPostgres(banco)
	contexto := context.Background()

	registrarTres := func(t *testing.T) []uuid.UUID {
		t.Helper()
		var identificadores []uuid.UUID
		for indice := range 3 {
			evento := registrarVideo(t, repositorio, novoVideoTeste(novoDonoTeste("ivo"), momentoBaseTeste.Add(time.Duration(indice)*time.Second)))
			identificadores = append(identificadores, evento.IdentificadorEvento)
		}
		return identificadores
	}
	extrairIdentificadores := func(eventos []casosdeuso.EventoSaida) []uuid.UUID {
		var identificadores []uuid.UUID
		for _, evento := range eventos {
			identificadores = append(identificadores, evento.IdentificadorEvento)
		}
		return identificadores
	}

	t.Run("deve parar no evento recusado, marcar so os anteriores e manter o resto pendente, em ordem", func(t *testing.T) {
		identificadores := registrarTres(t)
		erroBroker := errors.New("broker recusou")
		quantidadePublicados, erro := repositorioOutbox.PublicarPendentes(contexto, limiteLoteTeste, func(contexto context.Context, evento casosdeuso.EventoSaida) error {
			if evento.IdentificadorEvento == identificadores[1] {
				return erroBroker
			}
			return nil
		})
		if quantidadePublicados != 1 || !errors.Is(erro, erroBroker) {
			t.Fatalf("esperava 1 publicado e o erro do broker: %d %v", quantidadePublicados, erro)
		}
		if restantes := extrairIdentificadores(publicarTodos(t, repositorioOutbox)); !slices.Equal(restantes, identificadores[1:]) {
			t.Fatalf("esperava os dois ultimos em ordem, recebeu %v", restantes)
		}
	})

	t.Run("deve publicar cada evento no rastro em que ele foi gravado, e sem rastro os que nao tinham (RL21)", func(t *testing.T) {
		rastreamentoteste.GravarTrechos(t)
		contextoEnvio, trecho := rastreamento.IniciarTrecho(contexto, rastreamento.Requisicao, "envio", nil)
		defer trecho.Encerrar(false, nil)
		eventoRastreado, eventoSemRastro := novoEventoTeste("video.enviado"), novoEventoTeste("video.enviado")
		if erro := repositorio.RegistrarRecebido(contextoEnvio, novoVideoTeste(novoDonoTeste("rui"), momentoBaseTeste), eventoRastreado); erro != nil {
			t.Fatalf("registrar com rastro: %v", erro)
		}
		if erro := repositorio.RegistrarRecebido(contexto, novoVideoTeste(novoDonoTeste("rui"), momentoBaseTeste), eventoSemRastro); erro != nil {
			t.Fatalf("registrar sem rastro: %v", erro)
		}
		rastros := map[uuid.UUID]string{}
		if _, erro := repositorioOutbox.PublicarPendentes(contexto, limiteLoteTeste, func(contexto context.Context, evento casosdeuso.EventoSaida) error {
			rastros[evento.IdentificadorEvento] = rastreamento.LerContextoRastro(contexto)
			return nil
		}); erro != nil {
			t.Fatalf("publicar: %v", erro)
		}
		if esperado := rastreamento.LerContextoRastro(contextoEnvio); esperado == "" || rastros[eventoRastreado.IdentificadorEvento] != esperado || rastros[eventoSemRastro.IdentificadorEvento] != "" {
			t.Fatalf("rastros inesperados: %v", rastros)
		}
	})

	t.Run("deve respeitar o tamanho do lote", func(t *testing.T) {
		identificadores := registrarTres(t)
		quantidadePublicados, erro := repositorioOutbox.PublicarPendentes(contexto, 2, func(context.Context, casosdeuso.EventoSaida) error { return nil })
		if erro != nil || quantidadePublicados != 2 {
			t.Fatalf("esperava 2 publicados: %d %v", quantidadePublicados, erro)
		}
		if restantes := extrairIdentificadores(publicarTodos(t, repositorioOutbox)); !slices.Equal(restantes, identificadores[2:]) {
			t.Fatalf("esperava so o ultimo, recebeu %v", restantes)
		}
	})

	t.Run("deve pular os eventos que outra replica esta publicando", func(t *testing.T) {
		registrarTres(t)
		var publicadosPelaOutra int
		quantidadePublicados, erro := repositorioOutbox.PublicarPendentes(contexto, limiteLoteTeste, func(contexto context.Context, evento casosdeuso.EventoSaida) error {
			if publicadosPelaOutra == 0 {
				outraReplica, erro := NovoRepositorioOutboxPostgres(banco).PublicarPendentes(contexto, limiteLoteTeste, func(context.Context, casosdeuso.EventoSaida) error { return nil })
				if erro != nil {
					return erro
				}
				publicadosPelaOutra = outraReplica + 1
			}
			return nil
		})
		if erro != nil || quantidadePublicados != 3 || publicadosPelaOutra != 1 {
			t.Fatalf("a outra replica devia achar tudo travado: esta=%d outra=%d erro=%v", quantidadePublicados, publicadosPelaOutra-1, erro)
		}
	})
}
