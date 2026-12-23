// Package armazenamentoobjetos adapta o armazenamento compartilhado a porta dos casos de uso,
// traduzindo o objeto aberto e o erro de objeto inexistente.
package armazenamentoobjetos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/armazenamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
)

type armazenamentoCompartilhado interface {
	GravarObjeto(contexto context.Context, chave string, conteudo io.Reader) (int64, error)
	ApagarObjeto(contexto context.Context, chave string) error
	AbrirObjeto(contexto context.Context, chave string) (io.ReadCloser, int64, error)
	ListarChavesAntigas(contexto context.Context, prefixo string, modificadasAntesDe time.Time) ([]string, error)
}

type ArmazenamentoObjetos struct {
	armazenamento armazenamentoCompartilhado
}

func NovoArmazenamentoObjetos(armazenamento armazenamentoCompartilhado) *ArmazenamentoObjetos {
	return &ArmazenamentoObjetos{armazenamento: armazenamento}
}

func (adaptador *ArmazenamentoObjetos) GravarObjeto(contexto context.Context, chave string, conteudo io.Reader) (int64, error) {
	return adaptador.armazenamento.GravarObjeto(contexto, chave, conteudo)
}

func (adaptador *ArmazenamentoObjetos) ApagarObjeto(contexto context.Context, chave string) error {
	return adaptador.armazenamento.ApagarObjeto(contexto, chave)
}

func (adaptador *ArmazenamentoObjetos) AbrirObjeto(contexto context.Context, chave string) (casosdeuso.ObjetoAberto, error) {
	conteudo, tamanhoBytes, erro := adaptador.armazenamento.AbrirObjeto(contexto, chave)
	if errors.Is(erro, armazenamento.ErroObjetoInexistente) {
		return casosdeuso.ObjetoAberto{}, fmt.Errorf("%w: %w", casosdeuso.ErroObjetoInexistente, erro)
	}
	if erro != nil {
		return casosdeuso.ObjetoAberto{}, erro
	}
	return casosdeuso.ObjetoAberto{Conteudo: conteudo, TamanhoBytes: tamanhoBytes}, nil
}

func (adaptador *ArmazenamentoObjetos) ListarChavesAntigas(contexto context.Context, prefixo string, modificadasAntesDe time.Time) ([]string, error) {
	return adaptador.armazenamento.ListarChavesAntigas(contexto, prefixo, modificadasAntesDe)
}
