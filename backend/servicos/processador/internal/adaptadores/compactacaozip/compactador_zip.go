// Package compactacaozip gera o zip dos frames com o archive/zip da biblioteca padrao.
package compactacaozip

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/casosdeuso"
)

type CompactadorZip struct {
	registrador *slog.Logger
}

func NovoCompactadorZip(registrador *slog.Logger) *CompactadorZip {
	return &CompactadorZip{registrador: registrador}
}

// Compactar grava os frames sem recompressao (zip.Store): o PNG ja e comprimido, e o Deflate so
// gastaria CPU. Sobrescreve um zip antigo no mesmo caminho.
func (compactador *CompactadorZip) Compactar(contexto context.Context, caminhosFrames []string, caminhoZip string) (resumo casosdeuso.ResumoZip, erroFinal error) {
	_, trecho := rastreamento.IniciarTrecho(contexto, rastreamento.Interno, "gerar o zip", nil)
	defer func() { trecho.Encerrar(erroFinal != nil, nil) }()
	arquivo, erro := os.Create(caminhoZip)
	if erro != nil {
		return casosdeuso.ResumoZip{}, fmt.Errorf("criar o zip: %w", erro)
	}
	defer func() {
		if erro := arquivo.Close(); erro != nil && erroFinal == nil {
			erroFinal = fmt.Errorf("fechar o zip: %w", erro)
		}
	}()
	escritor := zip.NewWriter(arquivo)
	for _, caminhoFrame := range caminhosFrames {
		if erro := compactarEApagarFrame(escritor, caminhoFrame); erro != nil {
			return casosdeuso.ResumoZip{}, errors.Join(erro, escritor.Close())
		}
	}
	if erro := escritor.Close(); erro != nil {
		return casosdeuso.ResumoZip{}, fmt.Errorf("terminar o zip: %w", erro)
	}
	informacoes, erro := arquivo.Stat()
	if erro != nil {
		return casosdeuso.ResumoZip{}, fmt.Errorf("medir o zip: %w", erro)
	}
	return casosdeuso.ResumoZip{QuantidadeFrames: len(caminhosFrames), TamanhoBytes: informacoes.Size()}, nil
}

// compactarEApagarFrame apaga o PNG assim que ele entra no zip: um video de 10 min em 1080p gera
// perto de 2 GB de frames, e sem isso o disco teria os frames e o zip ao mesmo tempo.
func compactarEApagarFrame(escritor *zip.Writer, caminhoFrame string) error {
	if erro := adicionarFrame(escritor, caminhoFrame); erro != nil {
		return erro
	}
	if erro := os.Remove(caminhoFrame); erro != nil {
		return fmt.Errorf("apagar o frame ja compactado: %w", erro)
	}
	return nil
}

func adicionarFrame(escritor *zip.Writer, caminhoFrame string) (erroFinal error) {
	frame, erro := os.Open(caminhoFrame)
	if erro != nil {
		return fmt.Errorf("abrir o frame: %w", erro)
	}
	defer func() {
		if erro := frame.Close(); erro != nil && erroFinal == nil {
			erroFinal = fmt.Errorf("fechar o frame: %w", erro)
		}
	}()
	informacoes, erro := frame.Stat()
	if erro != nil {
		return fmt.Errorf("ler o frame: %w", erro)
	}
	destino, erro := escritor.CreateHeader(&zip.FileHeader{Name: filepath.Base(caminhoFrame), Method: zip.Store, Modified: informacoes.ModTime()})
	if erro != nil {
		return fmt.Errorf("adicionar o frame ao zip: %w", erro)
	}
	if _, erro := io.Copy(destino, frame); erro != nil {
		return fmt.Errorf("copiar o frame para o zip: %w", erro)
	}
	return nil
}

// LerResumoValido conta os frames de um zip gravado por uma tentativa anterior. Um zip que nao
// abre fica so no log: o video e processado de novo, e o zip novo o sobrescreve.
func (compactador *CompactadorZip) LerResumoValido(contexto context.Context, caminhoZip string) (casosdeuso.ResumoZip, bool) {
	leitor, erro := zip.OpenReader(caminhoZip)
	if erro != nil {
		compactador.registrador.WarnContext(contexto, "o zip existente nao abre; o video sera processado de novo", "erro", erro)
		return casosdeuso.ResumoZip{}, false
	}
	quantidadeFrames := len(leitor.File)
	if erro := leitor.Close(); erro != nil {
		compactador.registrador.WarnContext(contexto, "falha ao fechar o zip existente; o video sera processado de novo", "erro", erro)
		return casosdeuso.ResumoZip{}, false
	}
	informacoes, erro := os.Stat(caminhoZip)
	if erro != nil {
		compactador.registrador.WarnContext(contexto, "falha ao medir o zip existente; o video sera processado de novo", "erro", erro)
		return casosdeuso.ResumoZip{}, false
	}
	return casosdeuso.ResumoZip{QuantidadeFrames: quantidadeFrames, TamanhoBytes: informacoes.Size()}, true
}
