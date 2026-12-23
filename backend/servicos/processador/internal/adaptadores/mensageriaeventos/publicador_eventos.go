package mensageriaeventos

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/dominio"
)

var erroMotivoDesconhecido = errors.New("motivo de falha sem codigo no contrato")

// codigosMotivo traduz as falhas permanentes do dominio para o codigoMotivo do contrato.
var codigosMotivo = map[error]string{
	dominio.ErroVideoIlegivel:       eventos.MotivoVideoIlegivel,
	dominio.ErroFormatoNaoPermitido: eventos.MotivoFormatoNaoPermitido,
	dominio.ErroDuracaoExcedida:     eventos.MotivoDuracaoExcedida,
}

type publicadorMensagens interface {
	Publicar(contexto context.Context, mensagem mensageria.Mensagem) error
}

type PublicadorEventos struct {
	publicador publicadorMensagens
	obterAgora func() time.Time
}

func NovoPublicadorEventos(publicador publicadorMensagens, obterAgora func() time.Time) *PublicadorEventos {
	return &PublicadorEventos{publicador: publicador, obterAgora: obterAgora}
}

func (publicadorEventos *PublicadorEventos) PublicarProcessando(contexto context.Context, identificadorVideo uuid.UUID, tentativa int) error {
	return publicadorEventos.publicar(contexto, eventos.TipoVideoProcessando, eventos.VideoProcessando{
		IdentificadorVideo: identificadorVideo,
		Tentativa:          tentativa,
	})
}

func (publicadorEventos *PublicadorEventos) PublicarProcessado(contexto context.Context, resultado casosdeuso.ResultadoProcessamento) error {
	return publicadorEventos.publicar(contexto, eventos.TipoVideoProcessado, eventos.VideoProcessado{
		IdentificadorVideo: resultado.IdentificadorVideo,
		ChaveObjetoZip:     resultado.ChaveObjetoZip,
		QuantidadeFrames:   resultado.Resumo.QuantidadeFrames,
		TamanhoZipBytes:    resultado.Resumo.TamanhoBytes,
		Tentativa:          resultado.Tentativa,
	})
}

func (publicadorEventos *PublicadorEventos) PublicarFalhou(contexto context.Context, identificadorVideo uuid.UUID, motivo error, tentativa int) error {
	codigoMotivo, conhecido := codigosMotivo[motivo]
	if !conhecido {
		return fmt.Errorf("%w: %v", erroMotivoDesconhecido, motivo)
	}
	return publicadorEventos.publicar(contexto, eventos.TipoVideoFalhou, eventos.VideoFalhou{
		IdentificadorVideo: identificadorVideo,
		CodigoMotivo:       codigoMotivo,
		Tentativa:          tentativa,
	})
}

func (publicadorEventos *PublicadorEventos) publicar(contexto context.Context, tipo string, dadosEvento any) error {
	identificadorEvento := uuid.NewV7()
	corpo, erro := eventos.Codificar(identificadorEvento, tipo, publicadorEventos.obterAgora(), dadosEvento)
	if erro != nil {
		return erro
	}
	return publicadorEventos.publicador.Publicar(contexto, mensageria.Mensagem{
		Identificador:   identificadorEvento.String(),
		ChaveRoteamento: tipo,
		Corpo:           corpo,
	})
}
