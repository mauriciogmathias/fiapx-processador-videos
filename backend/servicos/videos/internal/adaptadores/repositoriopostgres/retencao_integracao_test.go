package repositoriopostgres

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

// gravarVideoFinalizado registra o video e aplica a finalizacao pedida, como os eventos fariam.
func gravarVideoFinalizado(t *testing.T, repositorio *RepositorioVideosPostgres, finalizar func(video *dominio.Video) bool) dominio.Video {
	t.Helper()
	video := novoVideoTeste(novoDonoTeste("rita"), momentoBaseTeste)
	registrarVideo(t, repositorio, video)
	erro := repositorio.AlterarVideo(context.Background(), video.Identificador, func(videoTravado *dominio.Video) (bool, []casosdeuso.EventoSaida, error) {
		return finalizar(videoTravado), nil, nil
	})
	if erro != nil {
		t.Fatalf("finalizar video: %v", erro)
	}
	gravado, erro := repositorio.BuscarPorIdentificador(context.Background(), video.Identificador)
	if erro != nil {
		t.Fatalf("buscar video: %v", erro)
	}
	return gravado
}

func concluirEm(momento time.Time) func(video *dominio.Video) bool {
	return func(video *dominio.Video) bool {
		alterado, _ := video.MarcarConcluido("zips/"+video.Identificador.String()+".zip", 10, momento)
		return alterado
	}
}

func identificadoresDe(videos []dominio.Video) []uuid.UUID {
	identificadores := make([]uuid.UUID, len(videos))
	for indice, video := range videos {
		identificadores[indice] = video.Identificador
	}
	return identificadores
}

func TestBuscarPorIdentificador(t *testing.T) {
	banco := abrirBancoMigrado(t)
	repositorio := NovoRepositorioVideosPostgres(banco)

	t.Run("deve devolver o video com as datas de exclusao do original e de expiracao", func(t *testing.T) {
		apagadoEm, expiradoEm := momentoBaseTeste.Add(time.Hour), momentoBaseTeste.Add(2*time.Hour)
		gravado := gravarVideoFinalizado(t, repositorio, func(video *dominio.Video) bool {
			concluirEm(momentoBaseTeste)(video)
			video.MarcarVideoOriginalApagado(apagadoEm)
			return video.MarcarArquivosExpirados(expiradoEm)
		})
		if !gravado.VideoOriginalApagadoEm.Equal(apagadoEm) || !gravado.ArquivosExpiradosEm.Equal(expiradoEm) || gravado.Status != dominio.StatusConcluido {
			t.Fatalf("video inesperado: %+v", gravado)
		}
	})

	t.Run("deve devolver ErroVideoNaoEncontrado para um video inexistente", func(t *testing.T) {
		if _, erro := repositorio.BuscarPorIdentificador(context.Background(), uuid.NewV7()); !errors.Is(erro, dominio.ErroVideoNaoEncontrado) {
			t.Fatalf("esperava ErroVideoNaoEncontrado, recebeu %v", erro)
		}
	})
}

func TestConsultasRetencaoPostgres(t *testing.T) {
	contexto := context.Background()

	t.Run("deve listar os finalizados ate a data, nao expirados, dos mais antigos aos mais novos e no limite do lote", func(t *testing.T) {
		banco := abrirBancoMigrado(t)
		repositorio := NovoRepositorioVideosPostgres(banco)
		consultas := NovasConsultasRetencaoPostgres(banco)
		maisAntigo := gravarVideoFinalizado(t, repositorio, concluirEm(momentoBaseTeste))
		comErro := gravarVideoFinalizado(t, repositorio, func(video *dominio.Video) bool {
			alterado, _ := video.MarcarErro(dominio.MotivoFalhaProcessamento, momentoBaseTeste.Add(time.Minute))
			return alterado
		})
		gravarVideoFinalizado(t, repositorio, concluirEm(momentoBaseTeste.Add(2*time.Minute)))
		gravarVideoFinalizado(t, repositorio, func(video *dominio.Video) bool {
			concluirEm(momentoBaseTeste)(video)
			return video.MarcarArquivosExpirados(momentoBaseTeste)
		})
		registrarVideo(t, repositorio, novoVideoTeste(novoDonoTeste("em-andamento"), momentoBaseTeste))

		vencidos, erro := consultas.ListarRetencaoVencida(contexto, momentoBaseTeste.Add(time.Minute), limiteLoteTeste)
		if erro != nil || !slices.Equal(identificadoresDe(vencidos), []uuid.UUID{maisAntigo.Identificador, comErro.Identificador}) {
			t.Fatalf("vencidos=%v erro=%v", identificadoresDe(vencidos), erro)
		}
		primeiroLote, erro := consultas.ListarRetencaoVencida(contexto, momentoBaseTeste.Add(time.Hour), 1)
		if erro != nil || !slices.Equal(identificadoresDe(primeiroLote), []uuid.UUID{maisAntigo.Identificador}) {
			t.Fatalf("lote=%v erro=%v", identificadoresDe(primeiroLote), erro)
		}
	})

	t.Run("deve listar so os concluidos com o original ainda guardado e nao expirados", func(t *testing.T) {
		banco := abrirBancoMigrado(t)
		repositorio := NovoRepositorioVideosPostgres(banco)
		consultas := NovasConsultasRetencaoPostgres(banco)
		pendente := gravarVideoFinalizado(t, repositorio, concluirEm(momentoBaseTeste))
		gravarVideoFinalizado(t, repositorio, func(video *dominio.Video) bool {
			concluirEm(momentoBaseTeste)(video)
			return video.MarcarVideoOriginalApagado(momentoBaseTeste)
		})
		gravarVideoFinalizado(t, repositorio, func(video *dominio.Video) bool {
			alterado, _ := video.MarcarErro(dominio.MotivoVideoIlegivel, momentoBaseTeste)
			return alterado
		})
		pendentes, erro := consultas.ListarOriginaisPendentes(contexto, limiteLoteTeste)
		if erro != nil || !slices.Equal(identificadoresDe(pendentes), []uuid.UUID{pendente.Identificador}) {
			t.Fatalf("pendentes=%v erro=%v", identificadoresDe(pendentes), erro)
		}
	})

	t.Run("deve devolver so os identificadores sem video no banco", func(t *testing.T) {
		banco := abrirBancoMigrado(t)
		repositorio := NovoRepositorioVideosPostgres(banco)
		consultas := NovasConsultasRetencaoPostgres(banco)
		existente := novoVideoTeste(novoDonoTeste("ana"), momentoBaseTeste)
		registrarVideo(t, repositorio, existente)
		orfao := uuid.NewV7()
		inexistentes, erro := consultas.FiltrarInexistentes(contexto, []uuid.UUID{existente.Identificador, orfao})
		if erro != nil || !slices.Equal(inexistentes, []uuid.UUID{orfao}) {
			t.Fatalf("inexistentes=%v erro=%v", inexistentes, erro)
		}
		if vazio, erro := consultas.FiltrarInexistentes(contexto, nil); erro != nil || len(vazio) != 0 {
			t.Fatalf("lista vazia: %v erro=%v", vazio, erro)
		}
	})

	t.Run("deve apagar da outbox so os eventos publicados antes da data", func(t *testing.T) {
		banco := abrirBancoMigrado(t)
		repositorio := NovoRepositorioVideosPostgres(banco)
		consultas := NovasConsultasRetencaoPostgres(banco)
		registrarVideo(t, repositorio, novoVideoTeste(novoDonoTeste("bia"), momentoBaseTeste))
		publicarTodos(t, NovoRepositorioOutboxPostgres(banco))
		registrarVideo(t, repositorio, novoVideoTeste(novoDonoTeste("caio"), momentoBaseTeste))

		if apagados, erro := consultas.ApagarEventosPublicadosAntesDe(contexto, time.Now().Add(-time.Hour)); erro != nil || apagados != 0 {
			t.Fatalf("nao devia apagar evento recente: apagados=%d erro=%v", apagados, erro)
		}
		if apagados, erro := consultas.ApagarEventosPublicadosAntesDe(contexto, time.Now().Add(time.Hour)); erro != nil || apagados != 1 {
			t.Fatalf("devia apagar so o publicado: apagados=%d erro=%v", apagados, erro)
		}
		var pendentes int
		if erro := banco.QueryRowContext(contexto, "SELECT count(*) FROM outbox WHERE publicado_em IS NULL").Scan(&pendentes); erro != nil || pendentes != 1 {
			t.Fatalf("o evento pendente devia continuar: pendentes=%d erro=%v", pendentes, erro)
		}
	})
}

func TestTravaExclusivaPostgres(t *testing.T) {
	banco := abrirBancoMigrado(t)
	contexto := context.Background()
	nomeTrava := "retencao-teste-" + uuid.NewV7().String()

	t.Run("deve pular a acao enquanto outra sessao tem a trava e executar depois que ela solta", func(t *testing.T) {
		trava := NovaTravaExclusivaPostgres(banco, nomeTrava)
		outraReplica := NovaTravaExclusivaPostgres(banco, nomeTrava)
		executouDentro := true
		executou, erro := trava.ExecutarComExclusividade(contexto, func(contexto context.Context) error {
			var erroDentro error
			executouDentro, erroDentro = outraReplica.ExecutarComExclusividade(contexto, func(context.Context) error {
				t.Error("a outra replica nao devia executar")
				return nil
			})
			return erroDentro
		})
		if erro != nil || !executou || executouDentro {
			t.Fatalf("executou=%v executouDentro=%v erro=%v", executou, executouDentro, erro)
		}
		if executou, erro := outraReplica.ExecutarComExclusividade(contexto, func(context.Context) error { return nil }); erro != nil || !executou {
			t.Fatalf("a trava devia estar livre: executou=%v erro=%v", executou, erro)
		}
	})

	t.Run("deve soltar a trava e devolver o erro quando a acao falha", func(t *testing.T) {
		trava := NovaTravaExclusivaPostgres(banco, nomeTrava)
		erroAcao := errors.New("falha na limpeza")
		if executou, erro := trava.ExecutarComExclusividade(contexto, func(context.Context) error { return erroAcao }); !executou || !errors.Is(erro, erroAcao) {
			t.Fatalf("executou=%v erro=%v", executou, erro)
		}
		if executou, erro := trava.ExecutarComExclusividade(contexto, func(context.Context) error { return nil }); erro != nil || !executou {
			t.Fatalf("a trava devia ter sido solta: executou=%v erro=%v", executou, erro)
		}
	})
}
