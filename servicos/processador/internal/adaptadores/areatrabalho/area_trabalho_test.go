package areatrabalho

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAreaTrabalho(t *testing.T) {
	t.Run("deve criar pastas diferentes dentro da pasta base", func(t *testing.T) {
		pastaBase := t.TempDir()
		areaTrabalho := NovaAreaTrabalho(pastaBase, slog.New(slog.DiscardHandler))
		primeira, erroPrimeira := areaTrabalho.CriarPasta()
		segunda, erroSegunda := areaTrabalho.CriarPasta()
		if erroPrimeira != nil || erroSegunda != nil || primeira == segunda || filepath.Dir(primeira) != pastaBase {
			t.Fatalf("primeira=%s segunda=%s erros=%v %v", primeira, segunda, erroPrimeira, erroSegunda)
		}
	})

	t.Run("deve falhar quando a pasta base nao existe", func(t *testing.T) {
		areaTrabalho := NovaAreaTrabalho(filepath.Join(t.TempDir(), "nao-existe"), slog.New(slog.DiscardHandler))
		if _, erro := areaTrabalho.CriarPasta(); !errors.Is(erro, fs.ErrNotExist) {
			t.Fatalf("esperava fs.ErrNotExist, recebeu %v", erro)
		}
	})

	t.Run("deve apagar a pasta com tudo o que tem dentro", func(t *testing.T) {
		areaTrabalho := NovaAreaTrabalho(t.TempDir(), slog.New(slog.DiscardHandler))
		pasta, erro := areaTrabalho.CriarPasta()
		if erro != nil {
			t.Fatal(erro)
		}
		if erro := os.WriteFile(filepath.Join(pasta, "video"), []byte("conteudo"), 0o600); erro != nil {
			t.Fatal(erro)
		}
		areaTrabalho.LiberarPasta(pasta)
		if _, erro := os.Stat(pasta); !errors.Is(erro, fs.ErrNotExist) {
			t.Fatalf("a pasta devia ter sido apagada: %v", erro)
		}
	})

	t.Run("deve apagar so as sobras do processador e manter o resto da pasta base", func(t *testing.T) {
		pastaBase := t.TempDir()
		areaTrabalho := NovaAreaTrabalho(pastaBase, slog.New(slog.DiscardHandler))
		sobra, erro := areaTrabalho.CriarPasta()
		if erro != nil {
			t.Fatal(erro)
		}
		pastaAlheia := filepath.Join(pastaBase, "video-de-outro-programa")
		if erro := os.Mkdir(pastaAlheia, 0o700); erro != nil {
			t.Fatal(erro)
		}
		if erro := areaTrabalho.ApagarSobras(); erro != nil {
			t.Fatal(erro)
		}
		if _, erro := os.Stat(sobra); !errors.Is(erro, fs.ErrNotExist) {
			t.Errorf("a sobra devia ter sido apagada: %v", erro)
		}
		if _, erro := os.Stat(pastaAlheia); erro != nil {
			t.Errorf("a pasta alheia devia continuar: %v", erro)
		}
	})

	t.Run("deve falhar ao apagar as sobras quando a pasta base nao existe", func(t *testing.T) {
		areaTrabalho := NovaAreaTrabalho(filepath.Join(t.TempDir(), "nao-existe"), slog.New(slog.DiscardHandler))
		if erro := areaTrabalho.ApagarSobras(); !errors.Is(erro, fs.ErrNotExist) {
			t.Fatalf("esperava fs.ErrNotExist, recebeu %v", erro)
		}
	})

	t.Run("deve registrar no log a pasta que nao pode ser apagada", func(t *testing.T) {
		var log bytes.Buffer
		areaTrabalho := NovaAreaTrabalho(t.TempDir(), slog.New(slog.NewTextHandler(&log, nil)))
		// Um caminho com byte nulo e recusado pelo sistema, inclusive para o root do container do CI.
		areaTrabalho.LiberarPasta("pasta\x00invalida")
		if !strings.Contains(log.String(), "falha ao apagar a pasta de trabalho") {
			t.Fatalf("esperava o aviso no log, recebeu %q", log.String())
		}
	})
}
