package armazenamentoobjetos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento/rastreamentoteste"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/casosdeuso"
)

var (
	contexto           = context.Background()
	erroArmazenamento  = errors.New("armazenamento fora do ar")
	conteudoVideoTeste = []byte("conteudo do video")
)

type armazenamentoTeste struct {
	objetos     map[string][]byte
	erroAbrir   error
	erroLeitura error
	erroGravar  error
	gravados    map[string][]byte
	fechados    int
}

func novoArmazenamentoTeste() *armazenamentoTeste {
	return &armazenamentoTeste{objetos: map[string][]byte{"videos/1.mp4": conteudoVideoTeste}, gravados: map[string][]byte{}}
}

type conteudoTeste struct {
	io.Reader
	armazenamento *armazenamentoTeste
}

func (conteudo conteudoTeste) Close() error {
	conteudo.armazenamento.fechados++
	return nil
}

func (armazenamentoObjetos *armazenamentoTeste) AbrirObjeto(contexto context.Context, chave string) (io.ReadCloser, int64, error) {
	if armazenamentoObjetos.erroAbrir != nil {
		return nil, 0, armazenamentoObjetos.erroAbrir
	}
	objeto, existe := armazenamentoObjetos.objetos[chave]
	if !existe {
		return nil, 0, fmt.Errorf("abrir %s: %w", chave, armazenamento.ErroObjetoInexistente)
	}
	var leitor io.Reader = bytes.NewReader(objeto)
	if armazenamentoObjetos.erroLeitura != nil {
		leitor = io.MultiReader(leitor, leitorComErro{armazenamentoObjetos.erroLeitura})
	}
	return conteudoTeste{Reader: leitor, armazenamento: armazenamentoObjetos}, int64(len(objeto)), nil
}

func (armazenamentoObjetos *armazenamentoTeste) GravarObjeto(contexto context.Context, chave string, conteudo io.Reader) (int64, error) {
	if armazenamentoObjetos.erroGravar != nil {
		return 0, armazenamentoObjetos.erroGravar
	}
	lido, erro := io.ReadAll(conteudo)
	armazenamentoObjetos.gravados[chave] = lido
	return int64(len(lido)), erro
}

type leitorComErro struct{ erro error }

func (leitor leitorComErro) Read([]byte) (int, error) { return 0, leitor.erro }

func TestBaixarParaArquivo(t *testing.T) {
	t.Run("deve gravar o objeto no arquivo e fecha-lo", func(t *testing.T) {
		armazenamentoObjetos := novoArmazenamentoTeste()
		caminho := filepath.Join(t.TempDir(), "video")
		if erro := NovoArmazenamentoObjetos(armazenamentoObjetos).BaixarParaArquivo(contexto, "videos/1.mp4", caminho); erro != nil {
			t.Fatal(erro)
		}
		conteudo, erro := os.ReadFile(caminho)
		if erro != nil || !bytes.Equal(conteudo, conteudoVideoTeste) || armazenamentoObjetos.fechados != 1 {
			t.Fatalf("conteudo=%q fechados=%d erro=%v", conteudo, armazenamentoObjetos.fechados, erro)
		}
	})

	t.Run("deve traduzir a chave inexistente para o erro da porta", func(t *testing.T) {
		erro := NovoArmazenamentoObjetos(novoArmazenamentoTeste()).BaixarParaArquivo(contexto, "zips/1.zip", filepath.Join(t.TempDir(), "zip"))
		if !errors.Is(erro, casosdeuso.ErroObjetoInexistente) {
			t.Fatalf("esperava casosdeuso.ErroObjetoInexistente, recebeu %v", erro)
		}
	})

	t.Run("deve devolver a falha do armazenamento sem confundi-la com chave inexistente", func(t *testing.T) {
		armazenamentoObjetos := novoArmazenamentoTeste()
		armazenamentoObjetos.erroAbrir = erroArmazenamento
		erro := NovoArmazenamentoObjetos(armazenamentoObjetos).BaixarParaArquivo(contexto, "videos/1.mp4", filepath.Join(t.TempDir(), "video"))
		if !errors.Is(erro, erroArmazenamento) || errors.Is(erro, casosdeuso.ErroObjetoInexistente) {
			t.Fatalf("esperava a falha do armazenamento, recebeu %v", erro)
		}
	})

	t.Run("deve devolver a falha no meio da copia e fechar o objeto", func(t *testing.T) {
		armazenamentoObjetos := novoArmazenamentoTeste()
		armazenamentoObjetos.erroLeitura = erroArmazenamento
		erro := NovoArmazenamentoObjetos(armazenamentoObjetos).BaixarParaArquivo(contexto, "videos/1.mp4", filepath.Join(t.TempDir(), "video"))
		if !errors.Is(erro, erroArmazenamento) || armazenamentoObjetos.fechados != 1 {
			t.Fatalf("erro=%v fechados=%d", erro, armazenamentoObjetos.fechados)
		}
	})

	t.Run("deve fechar o objeto quando o arquivo de destino nao pode ser criado", func(t *testing.T) {
		armazenamentoObjetos := novoArmazenamentoTeste()
		erro := NovoArmazenamentoObjetos(armazenamentoObjetos).BaixarParaArquivo(contexto, "videos/1.mp4", filepath.Join(t.TempDir(), "nao-existe", "video"))
		if !errors.Is(erro, fs.ErrNotExist) || armazenamentoObjetos.fechados != 1 {
			t.Fatalf("erro=%v fechados=%d", erro, armazenamentoObjetos.fechados)
		}
	})
}

func TestRastrearDownload(t *testing.T) {
	baixar := func(t *testing.T, armazenamentoObjetos *armazenamentoTeste, chave string) rastreamentoteste.Trecho {
		t.Helper()
		gravador := rastreamentoteste.GravarTrechos(t)
		// So o trecho interessa: os outros testes conferem o erro.
		_ = NovoArmazenamentoObjetos(armazenamentoObjetos).BaixarParaArquivo(contexto, chave, filepath.Join(t.TempDir(), "arquivo"))
		return gravador.Encerrados()[0]
	}

	t.Run("nao deve mostrar como falha o zip que ainda nao existe, o caso normal da primeira tentativa", func(t *testing.T) {
		if trecho := baixar(t, novoArmazenamentoTeste(), "zips/1.zip"); trecho.Falhou || trecho.Atributos["encontrado"] != "false" {
			t.Fatalf("trecho inesperado: %+v", trecho)
		}
	})
	t.Run("deve mostrar o objeto baixado", func(t *testing.T) {
		if trecho := baixar(t, novoArmazenamentoTeste(), "videos/1.mp4"); trecho.Falhou || trecho.Atributos["encontrado"] != "true" || trecho.Atributos["objeto"] != "videos/1.mp4" {
			t.Fatalf("trecho inesperado: %+v", trecho)
		}
	})
	t.Run("deve mostrar a falha do armazenamento, sem dizer se o objeto existe", func(t *testing.T) {
		armazenamentoObjetos := novoArmazenamentoTeste()
		armazenamentoObjetos.erroAbrir = erroArmazenamento
		if trecho := baixar(t, armazenamentoObjetos, "videos/1.mp4"); !trecho.Falhou || trecho.Atributos["encontrado"] != "" {
			t.Fatalf("trecho inesperado: %+v", trecho)
		}
	})
}

func TestGravarArquivo(t *testing.T) {
	t.Run("deve enviar o conteudo do arquivo na chave pedida", func(t *testing.T) {
		armazenamentoObjetos := novoArmazenamentoTeste()
		caminho := filepath.Join(t.TempDir(), "frames.zip")
		if erro := os.WriteFile(caminho, []byte("zip"), 0o600); erro != nil {
			t.Fatal(erro)
		}
		if erro := NovoArmazenamentoObjetos(armazenamentoObjetos).GravarArquivo(contexto, "zips/1.zip", caminho); erro != nil {
			t.Fatal(erro)
		}
		if string(armazenamentoObjetos.gravados["zips/1.zip"]) != "zip" {
			t.Fatalf("gravados=%v", armazenamentoObjetos.gravados)
		}
	})

	t.Run("deve falhar quando o arquivo nao existe", func(t *testing.T) {
		erro := NovoArmazenamentoObjetos(novoArmazenamentoTeste()).GravarArquivo(contexto, "zips/1.zip", filepath.Join(t.TempDir(), "frames.zip"))
		if !errors.Is(erro, fs.ErrNotExist) {
			t.Fatalf("esperava fs.ErrNotExist, recebeu %v", erro)
		}
	})

	t.Run("deve devolver a falha do armazenamento", func(t *testing.T) {
		armazenamentoObjetos := novoArmazenamentoTeste()
		armazenamentoObjetos.erroGravar = erroArmazenamento
		caminho := filepath.Join(t.TempDir(), "frames.zip")
		if erro := os.WriteFile(caminho, []byte("zip"), 0o600); erro != nil {
			t.Fatal(erro)
		}
		if erro := NovoArmazenamentoObjetos(armazenamentoObjetos).GravarArquivo(contexto, "zips/1.zip", caminho); !errors.Is(erro, erroArmazenamento) {
			t.Fatalf("esperava a falha do armazenamento, recebeu %v", erro)
		}
	})
}
