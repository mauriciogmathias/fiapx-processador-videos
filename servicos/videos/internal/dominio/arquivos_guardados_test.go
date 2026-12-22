package dominio

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestVerificarDownloadDisponivel(t *testing.T) {
	t.Run("deve liberar o download de um video concluido", func(t *testing.T) {
		if erro := novoVideoNoStatus(t, StatusConcluido).VerificarDownloadDisponivel(); erro != nil {
			t.Fatalf("nao esperava erro: %v", erro)
		}
	})

	for _, status := range []Status{StatusRecebido, StatusProcessando, StatusErro} {
		t.Run("deve recusar o download de um video "+string(status), func(t *testing.T) {
			if erro := novoVideoNoStatus(t, status).VerificarDownloadDisponivel(); !errors.Is(erro, ErroVideoNaoConcluido) {
				t.Fatalf("esperava ErroVideoNaoConcluido, recebeu %v", erro)
			}
		})
	}

	t.Run("deve recusar o download depois que a retencao apagou o zip", func(t *testing.T) {
		video := novoVideoNoStatus(t, StatusConcluido)
		video.MarcarArquivosExpirados(momentoEvento)
		if erro := video.VerificarDownloadDisponivel(); !errors.Is(erro, ErroArquivoExpirado) {
			t.Fatalf("esperava ErroArquivoExpirado, recebeu %v", erro)
		}
	})
}

func TestNomeArquivoDownload(t *testing.T) {
	casos := []struct{ nome, nomeArquivo, esperado string }{
		{"deve trocar a extensao do video por .zip", "aula 01.mp4", "aula 01.zip"},
		{"deve trocar so a ultima extensao", "aula.final.mkv", "aula.final.zip"},
		{"deve usar um nome padrao quando o nome enviado e so a extensao", ".mp4", "frames.zip"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			if obtido := (Video{NomeArquivo: caso.nomeArquivo}).NomeArquivoDownload(); obtido != caso.esperado {
				t.Fatalf("esperava %q, recebeu %q", caso.esperado, obtido)
			}
		})
	}
}

func TestChavesObjetosGuardados(t *testing.T) {
	casos := []struct {
		nome     string
		preparar func(t *testing.T) Video
		esperado []string
	}{
		{"deve guardar so o original enquanto o video nao termina", func(t *testing.T) Video {
			return novoVideoNoStatus(t, StatusProcessando)
		}, []string{"videos/x.mp4"}},
		{"deve guardar o original e o zip de um concluido cujo original ficou para tras", func(t *testing.T) Video {
			return novoVideoNoStatus(t, StatusConcluido)
		}, []string{"videos/x.mp4", "zips/x.zip"}},
		{"deve guardar so o zip depois que o original foi apagado", func(t *testing.T) Video {
			video := novoVideoNoStatus(t, StatusConcluido)
			video.MarcarVideoOriginalApagado(momentoEvento)
			return video
		}, []string{"zips/x.zip"}},
		{"nao deve guardar nada depois de expirado", func(t *testing.T) Video {
			video := novoVideoNoStatus(t, StatusConcluido)
			video.MarcarArquivosExpirados(momentoEvento)
			return video
		}, nil},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			if obtido := caso.preparar(t).ChavesObjetosGuardados(); !slices.Equal(obtido, caso.esperado) {
				t.Fatalf("esperava %v, recebeu %v", caso.esperado, obtido)
			}
		})
	}

	t.Run("deve incluir no video com ERRO o zip que o processador pode ter gravado", func(t *testing.T) {
		video := novoVideoNoStatus(t, StatusErro)
		esperado := []string{"videos/x.mp4", "zips/" + video.Identificador.String() + ".zip"}
		if obtido := video.ChavesObjetosGuardados(); !slices.Equal(obtido, esperado) {
			t.Fatalf("esperava %v, recebeu %v", esperado, obtido)
		}
	})
}

func TestMarcarArquivosExpirados(t *testing.T) {
	t.Run("deve registrar a expiracao e o original apagado sem mudar o status", func(t *testing.T) {
		video := novoVideoNoStatus(t, StatusConcluido)
		atualizadoAntes := video.AtualizadoEm
		if !video.MarcarArquivosExpirados(momentoEvento) {
			t.Fatal("esperava alteracao")
		}
		if video.Status != StatusConcluido || !video.ArquivosExpiradosEm.Equal(momentoEvento) || !video.VideoOriginalApagadoEm.Equal(momentoEvento) || !video.AtualizadoEm.Equal(atualizadoAntes) {
			t.Fatalf("video inesperado: %+v", video)
		}
	})

	t.Run("deve manter a data em que o original foi apagado na conclusao", func(t *testing.T) {
		video := novoVideoNoStatus(t, StatusConcluido)
		video.MarcarVideoOriginalApagado(momentoRecebimento)
		video.MarcarArquivosExpirados(momentoEvento)
		if !video.VideoOriginalApagadoEm.Equal(momentoRecebimento) {
			t.Fatalf("a data do original apagado mudou: %v", video.VideoOriginalApagadoEm)
		}
	})

	t.Run("nao deve alterar de novo um video ja expirado nem um original ja apagado", func(t *testing.T) {
		video := novoVideoNoStatus(t, StatusErro)
		video.MarcarArquivosExpirados(momentoEvento)
		if video.MarcarArquivosExpirados(momentoEvento.Add(time.Hour)) || video.MarcarVideoOriginalApagado(momentoEvento.Add(time.Hour)) {
			t.Fatal("nao esperava nova alteracao")
		}
	})
}
