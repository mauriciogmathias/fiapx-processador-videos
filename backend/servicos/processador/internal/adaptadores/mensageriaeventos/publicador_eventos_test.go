package mensageriaeventos

import (
	"context"
	"errors"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/dominio"
)

type publicadorMensagensTeste struct {
	erro      error
	mensagens []mensageria.Mensagem
}

func (publicador *publicadorMensagensTeste) Publicar(contexto context.Context, mensagem mensageria.Mensagem) error {
	publicador.mensagens = append(publicador.mensagens, mensagem)
	return publicador.erro
}

// lerPublicado confere o envelope do contrato e decodifica o conteudo do unico evento publicado.
func lerPublicado[Conteudo any](t *testing.T, publicador *publicadorMensagensTeste, tipo string) Conteudo {
	t.Helper()
	if len(publicador.mensagens) != 1 {
		t.Fatalf("esperava 1 mensagem, recebeu %d", len(publicador.mensagens))
	}
	mensagem := publicador.mensagens[0]
	envelope, erro := eventos.Decodificar(mensagem.Corpo)
	if erro != nil {
		t.Fatal(erro)
	}
	if mensagem.ChaveRoteamento != tipo || envelope.Tipo != tipo || mensagem.Identificador != envelope.IdentificadorEvento.String() || !envelope.OcorridoEm.Equal(momentoTeste) {
		t.Fatalf("envelope fora do contrato: mensagem=%+v envelope=%+v", mensagem, envelope)
	}
	var conteudo Conteudo
	if erro := envelope.LerDados(&conteudo); erro != nil {
		t.Fatal(erro)
	}
	return conteudo
}

func TestPublicarEventos(t *testing.T) {
	t.Run("deve publicar video.processando com o numero da tentativa", func(t *testing.T) {
		publicador := &publicadorMensagensTeste{}
		if erro := NovoPublicadorEventos(publicador, obterMomentoTeste).PublicarProcessando(contexto, videoTeste, 2); erro != nil {
			t.Fatal(erro)
		}
		esperado := eventos.VideoProcessando{IdentificadorVideo: videoTeste, Tentativa: 2}
		if publicado := lerPublicado[eventos.VideoProcessando](t, publicador, eventos.TipoVideoProcessando); publicado != esperado {
			t.Fatalf("publicado=%+v", publicado)
		}
	})

	t.Run("deve publicar video.processado com a chave, os frames e o tamanho do zip", func(t *testing.T) {
		publicador := &publicadorMensagensTeste{}
		erro := NovoPublicadorEventos(publicador, obterMomentoTeste).PublicarProcessado(contexto, casosdeuso.ResultadoProcessamento{
			IdentificadorVideo: videoTeste, ChaveObjetoZip: "zips/1.zip", Resumo: casosdeuso.ResumoZip{QuantidadeFrames: 3, TamanhoBytes: 900}, Tentativa: 1,
		})
		if erro != nil {
			t.Fatal(erro)
		}
		esperado := eventos.VideoProcessado{IdentificadorVideo: videoTeste, ChaveObjetoZip: "zips/1.zip", QuantidadeFrames: 3, TamanhoZipBytes: 900, Tentativa: 1}
		if publicado := lerPublicado[eventos.VideoProcessado](t, publicador, eventos.TipoVideoProcessado); publicado != esperado {
			t.Fatalf("publicado=%+v", publicado)
		}
	})

	t.Run("deve publicar video.falhou com o codigo do contrato para cada falha permanente", func(t *testing.T) {
		codigosEsperados := map[error]string{
			dominio.ErroVideoIlegivel:       "VIDEO_ILEGIVEL",
			dominio.ErroFormatoNaoPermitido: "FORMATO_NAO_PERMITIDO",
			dominio.ErroDuracaoExcedida:     "DURACAO_EXCEDIDA",
		}
		for motivo, codigo := range codigosEsperados {
			publicador := &publicadorMensagensTeste{}
			if erro := NovoPublicadorEventos(publicador, obterMomentoTeste).PublicarFalhou(contexto, videoTeste, motivo, 1); erro != nil {
				t.Fatal(erro)
			}
			esperado := eventos.VideoFalhou{IdentificadorVideo: videoTeste, CodigoMotivo: codigo, Tentativa: 1}
			if publicado := lerPublicado[eventos.VideoFalhou](t, publicador, eventos.TipoVideoFalhou); publicado != esperado {
				t.Errorf("publicado=%+v", publicado)
			}
		}
	})

	t.Run("nao deve publicar um motivo sem codigo no contrato", func(t *testing.T) {
		publicador := &publicadorMensagensTeste{}
		erro := NovoPublicadorEventos(publicador, obterMomentoTeste).PublicarFalhou(contexto, videoTeste, erroTemporario, 1)
		if !errors.Is(erro, erroMotivoDesconhecido) || len(publicador.mensagens) != 0 {
			t.Fatalf("erro=%v mensagens=%d", erro, len(publicador.mensagens))
		}
	})

	t.Run("deve devolver a falha quando o broker nao aceita a mensagem (RF05)", func(t *testing.T) {
		publicador := &publicadorMensagensTeste{erro: mensageria.ErroMensagemNaoRoteada}
		if erro := NovoPublicadorEventos(publicador, obterMomentoTeste).PublicarProcessando(contexto, videoTeste, 1); !errors.Is(erro, mensageria.ErroMensagemNaoRoteada) {
			t.Fatalf("erro=%v", erro)
		}
	})
}
