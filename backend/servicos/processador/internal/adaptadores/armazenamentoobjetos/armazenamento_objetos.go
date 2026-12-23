// Package armazenamentoobjetos liga a porta de armazenamento do processador ao armazenamento de
// objetos compartilhado (SeaweedFS pela API S3), trocando objetos por arquivos da pasta de trabalho.
package armazenamentoobjetos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/casosdeuso"
)

type armazenamentoCompartilhado interface {
	AbrirObjeto(contexto context.Context, chave string) (io.ReadCloser, int64, error)
	GravarObjeto(contexto context.Context, chave string, conteudo io.Reader) (int64, error)
}

type ArmazenamentoObjetos struct {
	armazenamento armazenamentoCompartilhado
}

func NovoArmazenamentoObjetos(armazenamentoObjetos armazenamentoCompartilhado) *ArmazenamentoObjetos {
	return &ArmazenamentoObjetos{armazenamento: armazenamentoObjetos}
}

// BaixarParaArquivo copia o objeto em streaming, sem carregar o video inteiro na memoria.
func (armazenamentoObjetos *ArmazenamentoObjetos) BaixarParaArquivo(contexto context.Context, chave string, caminhoDestino string) (erroFinal error) {
	contexto, trecho := rastreamento.IniciarTrecho(contexto, rastreamento.Interno, "baixar do armazenamento", rastreamento.Atributos{"objeto": chave})
	defer func() {
		// Nao achar o objeto e uma resposta esperada: e assim que se descobre que o zip ainda nao existe.
		if erroFinal == nil || errors.Is(erroFinal, casosdeuso.ErroObjetoInexistente) {
			trecho.Encerrar(false, rastreamento.Atributos{"encontrado": strconv.FormatBool(erroFinal == nil)})
			return
		}
		trecho.Encerrar(true, nil)
	}()
	conteudo, _, erro := armazenamentoObjetos.armazenamento.AbrirObjeto(contexto, chave)
	if errors.Is(erro, armazenamento.ErroObjetoInexistente) {
		return fmt.Errorf("baixar %s: %w", chave, casosdeuso.ErroObjetoInexistente)
	}
	if erro != nil {
		return fmt.Errorf("baixar %s: %w", chave, erro)
	}
	defer func() {
		if erro := conteudo.Close(); erro != nil && erroFinal == nil {
			erroFinal = fmt.Errorf("fechar o objeto %s: %w", chave, erro)
		}
	}()
	destino, erro := os.Create(caminhoDestino)
	if erro != nil {
		return fmt.Errorf("criar o arquivo de %s: %w", chave, erro)
	}
	_, erroCopia := io.Copy(destino, conteudo)
	if erro := errors.Join(erroCopia, destino.Close()); erro != nil {
		return fmt.Errorf("baixar %s: %w", chave, erro)
	}
	return nil
}

func (armazenamentoObjetos *ArmazenamentoObjetos) GravarArquivo(contexto context.Context, chave string, caminhoOrigem string) (erroFinal error) {
	contexto, trecho := rastreamento.IniciarTrecho(contexto, rastreamento.Interno, "gravar no armazenamento", rastreamento.Atributos{"objeto": chave})
	defer func() { trecho.Encerrar(erroFinal != nil, nil) }()
	origem, erro := os.Open(caminhoOrigem)
	if erro != nil {
		return fmt.Errorf("abrir o arquivo de %s: %w", chave, erro)
	}
	defer func() {
		if erro := origem.Close(); erro != nil && erroFinal == nil {
			erroFinal = fmt.Errorf("fechar o arquivo de %s: %w", chave, erro)
		}
	}()
	if _, erro := armazenamentoObjetos.armazenamento.GravarObjeto(contexto, chave, origem); erro != nil {
		return fmt.Errorf("gravar %s: %w", chave, erro)
	}
	return nil
}
