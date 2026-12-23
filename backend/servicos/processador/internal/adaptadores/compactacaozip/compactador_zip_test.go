package compactacaozip

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// criarFrames grava arquivos com conteudo conhecido no lugar dos PNGs: o compactador nao le o
// conteudo, so copia.
func criarFrames(t *testing.T, pasta string, quantidade int) []string {
	t.Helper()
	caminhos := make([]string, quantidade)
	for indice := range caminhos {
		caminhos[indice] = filepath.Join(pasta, "frame_000"+string(rune('1'+indice))+".png")
		if erro := os.WriteFile(caminhos[indice], []byte("png "+string(rune('1'+indice))), 0o600); erro != nil {
			t.Fatal(erro)
		}
	}
	return caminhos
}

func novoCompactadorComLog() (*CompactadorZip, *bytes.Buffer) {
	var log bytes.Buffer
	return NovoCompactadorZip(slog.New(slog.NewTextHandler(&log, nil))), &log
}

func TestCompactar(t *testing.T) {
	t.Run("deve gravar os frames em ordem, sem recompressao, e devolver a quantidade e o tamanho", func(t *testing.T) {
		pasta := t.TempDir()
		caminhoZip := filepath.Join(pasta, "frames.zip")
		compactador, _ := novoCompactadorComLog()
		resumo, erro := compactador.Compactar(context.Background(), criarFrames(t, pasta, 3), caminhoZip)
		if erro != nil {
			t.Fatal(erro)
		}
		informacoes, erro := os.Stat(caminhoZip)
		if erro != nil || resumo.QuantidadeFrames != 3 || resumo.TamanhoBytes != informacoes.Size() {
			t.Fatalf("resumo=%+v tamanho real=%v erro=%v", resumo, informacoes, erro)
		}
		leitor, erro := zip.OpenReader(caminhoZip)
		if erro != nil {
			t.Fatal(erro)
		}
		defer fecharLeitor(t, leitor)
		for indice, arquivo := range leitor.File {
			esperado := "frame_000" + string(rune('1'+indice)) + ".png"
			conteudo := lerEntrada(t, arquivo)
			if arquivo.Name != esperado || arquivo.Method != zip.Store || conteudo != "png "+string(rune('1'+indice)) {
				t.Errorf("entrada %d: nome=%s metodo=%d conteudo=%q", indice, arquivo.Name, arquivo.Method, conteudo)
			}
		}
	})

	t.Run("deve apagar cada frame depois de compacta-lo, para nao ocupar o disco duas vezes", func(t *testing.T) {
		pasta := t.TempDir()
		caminhosFrames := criarFrames(t, pasta, 2)
		compactador, _ := novoCompactadorComLog()
		if _, erro := compactador.Compactar(context.Background(), caminhosFrames, filepath.Join(pasta, "frames.zip")); erro != nil {
			t.Fatal(erro)
		}
		for _, caminho := range caminhosFrames {
			if _, erro := os.Stat(caminho); !errors.Is(erro, fs.ErrNotExist) {
				t.Errorf("o frame %s devia ter sido apagado: %v", caminho, erro)
			}
		}
	})

	t.Run("deve sobrescrever um zip invalido baixado no mesmo caminho", func(t *testing.T) {
		pasta := t.TempDir()
		caminhoZip := filepath.Join(pasta, "frames.zip")
		if erro := os.WriteFile(caminhoZip, []byte("lixo de uma tentativa antiga"), 0o600); erro != nil {
			t.Fatal(erro)
		}
		compactador, _ := novoCompactadorComLog()
		if _, erro := compactador.Compactar(context.Background(), criarFrames(t, pasta, 1), caminhoZip); erro != nil {
			t.Fatal(erro)
		}
		if resumo, valido := compactador.LerResumoValido(context.Background(), caminhoZip); !valido || resumo.QuantidadeFrames != 1 {
			t.Fatalf("resumo=%+v valido=%v", resumo, valido)
		}
	})

	t.Run("deve falhar quando um frame nao existe", func(t *testing.T) {
		pasta := t.TempDir()
		compactador, _ := novoCompactadorComLog()
		_, erro := compactador.Compactar(context.Background(), []string{filepath.Join(pasta, "frame_0001.png")}, filepath.Join(pasta, "frames.zip"))
		if !errors.Is(erro, fs.ErrNotExist) {
			t.Fatalf("esperava fs.ErrNotExist, recebeu %v", erro)
		}
	})

	t.Run("deve falhar quando o zip nao pode ser criado", func(t *testing.T) {
		pasta := t.TempDir()
		compactador, _ := novoCompactadorComLog()
		_, erro := compactador.Compactar(context.Background(), criarFrames(t, pasta, 1), filepath.Join(pasta, "pasta-que-nao-existe", "frames.zip"))
		if !errors.Is(erro, fs.ErrNotExist) {
			t.Fatalf("esperava fs.ErrNotExist, recebeu %v", erro)
		}
	})
}

func TestLerResumoValido(t *testing.T) {
	t.Run("deve contar os frames de um zip valido", func(t *testing.T) {
		pasta := t.TempDir()
		caminhoZip := filepath.Join(pasta, "frames.zip")
		compactador, _ := novoCompactadorComLog()
		gerado, erro := compactador.Compactar(context.Background(), criarFrames(t, pasta, 3), caminhoZip)
		if erro != nil {
			t.Fatal(erro)
		}
		if resumo, valido := compactador.LerResumoValido(context.Background(), caminhoZip); !valido || resumo != gerado {
			t.Fatalf("resumo=%+v valido=%v esperado=%+v", resumo, valido, gerado)
		}
	})

	t.Run("deve recusar e registrar no log um arquivo que nao e zip", func(t *testing.T) {
		caminhoZip := filepath.Join(t.TempDir(), "frames.zip")
		if erro := os.WriteFile(caminhoZip, []byte("PK\x03\x04 zip pela metade"), 0o600); erro != nil {
			t.Fatal(erro)
		}
		compactador, log := novoCompactadorComLog()
		if _, valido := compactador.LerResumoValido(context.Background(), caminhoZip); valido || !strings.Contains(log.String(), "processado de novo") {
			t.Fatalf("valido=%v log=%q", valido, log.String())
		}
	})
}

func lerEntrada(t *testing.T, arquivo *zip.File) string {
	t.Helper()
	leitor, erro := arquivo.Open()
	if erro != nil {
		t.Fatal(erro)
	}
	defer fecharLeitor(t, leitor)
	conteudo, erro := io.ReadAll(leitor)
	if erro != nil {
		t.Fatal(erro)
	}
	return string(conteudo)
}

func fecharLeitor(t *testing.T, leitor io.Closer) {
	t.Helper()
	if erro := leitor.Close(); erro != nil {
		t.Error(erro)
	}
}
