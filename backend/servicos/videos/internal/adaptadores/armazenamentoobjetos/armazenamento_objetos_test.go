package armazenamentoobjetos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
)

type armazenamentoFalso struct {
	objetos        map[string][]byte
	erroAbertura   error
	chavesApagadas []string
	prefixoListado string
}

func (falso *armazenamentoFalso) GravarObjeto(contexto context.Context, chave string, conteudo io.Reader) (int64, error) {
	lido, erro := io.ReadAll(conteudo)
	falso.objetos[chave] = lido
	return int64(len(lido)), erro
}

func (falso *armazenamentoFalso) ApagarObjeto(contexto context.Context, chave string) error {
	falso.chavesApagadas = append(falso.chavesApagadas, chave)
	return nil
}

func (falso *armazenamentoFalso) AbrirObjeto(contexto context.Context, chave string) (io.ReadCloser, int64, error) {
	if falso.erroAbertura != nil {
		return nil, 0, falso.erroAbertura
	}
	conteudo, existe := falso.objetos[chave]
	if !existe {
		return nil, 0, fmt.Errorf("abrir o objeto %s: %w", chave, armazenamento.ErroObjetoInexistente)
	}
	return io.NopCloser(bytes.NewReader(conteudo)), int64(len(conteudo)), nil
}

func (falso *armazenamentoFalso) ListarChavesAntigas(contexto context.Context, prefixo string, modificadasAntesDe time.Time) ([]string, error) {
	falso.prefixoListado = prefixo
	return []string{prefixo + "a.mp4"}, nil
}

func TestArmazenamentoObjetos(t *testing.T) {
	contexto := context.Background()
	novo := func() (*armazenamentoFalso, *ArmazenamentoObjetos) {
		falso := &armazenamentoFalso{objetos: map[string][]byte{}}
		return falso, NovoArmazenamentoObjetos(falso)
	}

	t.Run("deve gravar, abrir com o tamanho, listar e apagar repassando ao armazenamento", func(t *testing.T) {
		falso, adaptador := novo()
		if tamanho, erro := adaptador.GravarObjeto(contexto, "zips/a.zip", bytes.NewReader([]byte("zip"))); erro != nil || tamanho != 3 {
			t.Fatalf("tamanho=%d erro=%v", tamanho, erro)
		}
		objeto, erro := adaptador.AbrirObjeto(contexto, "zips/a.zip")
		if erro != nil || objeto.TamanhoBytes != 3 {
			t.Fatalf("objeto=%+v erro=%v", objeto, erro)
		}
		chaves, erro := adaptador.ListarChavesAntigas(contexto, "videos/", time.Now())
		if erro != nil || !slices.Equal(chaves, []string{"videos/a.mp4"}) || falso.prefixoListado != "videos/" {
			t.Fatalf("chaves=%v erro=%v", chaves, erro)
		}
		if erro := adaptador.ApagarObjeto(contexto, "zips/a.zip"); erro != nil || !slices.Equal(falso.chavesApagadas, []string{"zips/a.zip"}) {
			t.Fatalf("erro=%v apagadas=%v", erro, falso.chavesApagadas)
		}
	})

	t.Run("deve traduzir o objeto inexistente para o erro da porta", func(t *testing.T) {
		_, adaptador := novo()
		if _, erro := adaptador.AbrirObjeto(contexto, "zips/nao-existe.zip"); !errors.Is(erro, casosdeuso.ErroObjetoInexistente) {
			t.Fatalf("esperava casosdeuso.ErroObjetoInexistente, recebeu %v", erro)
		}
	})

	t.Run("deve repassar as outras falhas sem traduzir", func(t *testing.T) {
		falso, adaptador := novo()
		falso.erroAbertura = errors.New("armazenamento fora do ar")
		if _, erro := adaptador.AbrirObjeto(contexto, "zips/a.zip"); !errors.Is(erro, falso.erroAbertura) || errors.Is(erro, casosdeuso.ErroObjetoInexistente) {
			t.Fatalf("erro inesperado: %v", erro)
		}
	})
}
