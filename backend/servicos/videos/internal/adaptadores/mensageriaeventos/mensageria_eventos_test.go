package mensageriaeventos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento/rastreamentoteste"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

var (
	identificadorVideoTeste = uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30")
	momentoTeste            = time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
)

// atualizadorTeste guarda a chamada recebida e devolve o erro configurado.
type atualizadorTeste struct {
	chamada       string
	video         uuid.UUID
	chaveZip      string
	frames        int
	motivo        dominio.MotivoErro
	erroDevolvido error
}

func (atualizador *atualizadorTeste) MarcarProcessando(contexto context.Context, identificadorVideo uuid.UUID) error {
	atualizador.chamada, atualizador.video = "processando", identificadorVideo
	return atualizador.erroDevolvido
}

func (atualizador *atualizadorTeste) MarcarConcluido(contexto context.Context, identificadorVideo uuid.UUID, chaveObjetoZip string, quantidadeFrames int) error {
	atualizador.chamada, atualizador.video, atualizador.chaveZip, atualizador.frames = "concluido", identificadorVideo, chaveObjetoZip, quantidadeFrames
	return atualizador.erroDevolvido
}

func (atualizador *atualizadorTeste) MarcarErro(contexto context.Context, identificadorVideo uuid.UUID, motivo dominio.MotivoErro) error {
	atualizador.chamada, atualizador.video, atualizador.motivo = "erro", identificadorVideo, motivo
	return atualizador.erroDevolvido
}

func codificarEvento(t *testing.T, tipo string, dadosEvento any) mensageria.Entrega {
	t.Helper()
	corpo, erro := eventos.Codificar(uuid.NewV7(), tipo, momentoTeste, dadosEvento)
	if erro != nil {
		t.Fatalf("codificar evento: %v", erro)
	}
	return mensageria.Entrega{Corpo: corpo, NumeroTentativa: 1}
}

func novoTratador(atualizador *atualizadorTeste) *TratadorEventos {
	return NovoTratadorEventos(atualizador, slog.New(slog.DiscardHandler))
}

func TestTratarEventoStatus(t *testing.T) {
	t.Run("deve marcar processando e aceitar", func(t *testing.T) {
		atualizador := &atualizadorTeste{}
		resposta := novoTratador(atualizador).TratarEventoStatus(context.Background(),
			codificarEvento(t, eventos.TipoVideoProcessando, eventos.VideoProcessando{IdentificadorVideo: identificadorVideoTeste, Tentativa: 1}))
		if resposta != mensageria.Aceitar || atualizador.chamada != "processando" || atualizador.video != identificadorVideoTeste {
			t.Fatalf("resposta=%v atualizador=%+v", resposta, atualizador)
		}
	})

	t.Run("deve marcar concluido com o zip e os frames e aceitar", func(t *testing.T) {
		atualizador := &atualizadorTeste{}
		resposta := novoTratador(atualizador).TratarEventoStatus(context.Background(), codificarEvento(t, eventos.TipoVideoProcessado,
			eventos.VideoProcessado{IdentificadorVideo: identificadorVideoTeste, ChaveObjetoZip: "zips/x.zip", QuantidadeFrames: 245, TamanhoZipBytes: 10, Tentativa: 1}))
		if resposta != mensageria.Aceitar || atualizador.chamada != "concluido" || atualizador.chaveZip != "zips/x.zip" || atualizador.frames != 245 {
			t.Fatalf("resposta=%v atualizador=%+v", resposta, atualizador)
		}
	})

	t.Run("deve marcar erro com o motivo do evento e aceitar", func(t *testing.T) {
		atualizador := &atualizadorTeste{}
		resposta := novoTratador(atualizador).TratarEventoStatus(context.Background(), codificarEvento(t, eventos.TipoVideoFalhou,
			eventos.VideoFalhou{IdentificadorVideo: identificadorVideoTeste, CodigoMotivo: eventos.MotivoDuracaoExcedida, Tentativa: 1}))
		if resposta != mensageria.Aceitar || atualizador.chamada != "erro" || atualizador.motivo != dominio.MotivoDuracaoExcedida {
			t.Fatalf("resposta=%v atualizador=%+v", resposta, atualizador)
		}
	})

	casosDescarte := []struct {
		nome    string
		entrega func(t *testing.T) mensageria.Entrega
		erro    error
	}{
		{"deve descartar um corpo que nao e envelope", func(t *testing.T) mensageria.Entrega {
			return mensageria.Entrega{Corpo: []byte("nao e json")}
		}, nil},
		{"deve descartar um tipo que nao e desta fila", func(t *testing.T) mensageria.Entrega {
			return codificarEvento(t, eventos.TipoVideoEnviado, eventos.VideoEnviado{IdentificadorVideo: identificadorVideoTeste})
		}, nil},
		{"deve descartar dados com o formato errado", func(t *testing.T) mensageria.Entrega {
			return codificarEvento(t, eventos.TipoVideoProcessado, map[string]string{"quantidadeFrames": "muitos"})
		}, nil},
		{"deve descartar o evento de um video que nao existe", func(t *testing.T) mensageria.Entrega {
			return codificarEvento(t, eventos.TipoVideoProcessando, eventos.VideoProcessando{IdentificadorVideo: identificadorVideoTeste})
		}, dominio.ErroVideoNaoEncontrado},
		{"deve descartar um resultado invalido", func(t *testing.T) mensageria.Entrega {
			return codificarEvento(t, eventos.TipoVideoProcessado, eventos.VideoProcessado{IdentificadorVideo: identificadorVideoTeste})
		}, dominio.ErroResultadoInvalido},
		{"deve descartar um motivo de erro desconhecido", func(t *testing.T) mensageria.Entrega {
			return codificarEvento(t, eventos.TipoVideoFalhou, eventos.VideoFalhou{IdentificadorVideo: identificadorVideoTeste, CodigoMotivo: "OUTRO"})
		}, dominio.ErroMotivoDesconhecido},
	}
	for _, caso := range casosDescarte {
		t.Run(caso.nome, func(t *testing.T) {
			if resposta := novoTratador(&atualizadorTeste{erroDevolvido: caso.erro}).TratarEventoStatus(context.Background(), caso.entrega(t)); resposta != mensageria.Descartar {
				t.Fatalf("esperava Descartar, recebeu %v", resposta)
			}
		})
	}

	t.Run("deve aceitar a conclusao gravada quando so a exclusao do original ficou para depois", func(t *testing.T) {
		atualizador := &atualizadorTeste{erroDevolvido: fmt.Errorf("%w: armazenamento fora do ar", casosdeuso.ErroApagarOriginalAdiado)}
		resposta := novoTratador(atualizador).TratarEventoStatus(context.Background(),
			codificarEvento(t, eventos.TipoVideoProcessado, eventos.VideoProcessado{IdentificadorVideo: identificadorVideoTeste, ChaveObjetoZip: "zips/x.zip", QuantidadeFrames: 10}))
		if resposta != mensageria.Aceitar {
			t.Fatalf("esperava Aceitar, recebeu %v", resposta)
		}
	})

	t.Run("deve repetir com falha marcada quando o banco falha", func(t *testing.T) {
		atualizador := &atualizadorTeste{erroDevolvido: errors.New("banco fora do ar")}
		resposta := novoTratador(atualizador).TratarEventoStatus(context.Background(),
			codificarEvento(t, eventos.TipoVideoProcessando, eventos.VideoProcessando{IdentificadorVideo: identificadorVideoTeste}))
		if resposta != mensageria.RepetirComFalha {
			t.Fatalf("esperava RepetirComFalha, recebeu %v", resposta)
		}
	})
}

func TestTratarMensagemMorta(t *testing.T) {
	t.Run("deve marcar o video como erro de processamento e aceitar", func(t *testing.T) {
		atualizador := &atualizadorTeste{}
		resposta := novoTratador(atualizador).TratarMensagemMorta(context.Background(),
			codificarEvento(t, eventos.TipoVideoEnviado, eventos.VideoEnviado{IdentificadorVideo: identificadorVideoTeste, ChaveObjetoVideo: "videos/x.mp4"}))
		if resposta != mensageria.Aceitar || atualizador.chamada != "erro" || atualizador.motivo != dominio.MotivoFalhaProcessamento || atualizador.video != identificadorVideoTeste {
			t.Fatalf("resposta=%v atualizador=%+v", resposta, atualizador)
		}
	})

	t.Run("deve descartar uma mensagem morta que nao e video.enviado", func(t *testing.T) {
		atualizador := &atualizadorTeste{}
		resposta := novoTratador(atualizador).TratarMensagemMorta(context.Background(),
			codificarEvento(t, eventos.TipoVideoProcessando, eventos.VideoProcessando{IdentificadorVideo: identificadorVideoTeste}))
		if resposta != mensageria.Descartar || atualizador.chamada != "" {
			t.Fatalf("resposta=%v atualizador=%+v", resposta, atualizador)
		}
	})

	t.Run("deve descartar uma mensagem morta ilegivel", func(t *testing.T) {
		for _, corpo := range []string{"{", `{"idEvento":"0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30","tipo":"video.enviado","versao":1,"dados":[]}`} {
			if resposta := novoTratador(&atualizadorTeste{}).TratarMensagemMorta(context.Background(), mensageria.Entrega{Corpo: []byte(corpo)}); resposta != mensageria.Descartar {
				t.Fatalf("esperava Descartar para %q, recebeu %v", corpo, resposta)
			}
		}
	})

	t.Run("deve repetir com falha marcada quando o banco falha", func(t *testing.T) {
		resposta := novoTratador(&atualizadorTeste{erroDevolvido: errors.New("banco fora do ar")}).TratarMensagemMorta(context.Background(),
			codificarEvento(t, eventos.TipoVideoEnviado, eventos.VideoEnviado{IdentificadorVideo: identificadorVideoTeste}))
		if resposta != mensageria.RepetirComFalha {
			t.Fatalf("esperava RepetirComFalha, recebeu %v", resposta)
		}
	})
}

type publicadorTeste struct {
	mensagem      mensageria.Mensagem
	erroDevolvido error
}

func (publicador *publicadorTeste) Publicar(contexto context.Context, mensagem mensageria.Mensagem) error {
	publicador.mensagem = mensagem
	return publicador.erroDevolvido
}

func TestPublicadorEventos(t *testing.T) {
	t.Run("deve publicar com o message-id igual ao idEvento e a chave de roteamento do evento", func(t *testing.T) {
		publicador := &publicadorTeste{}
		evento := casosdeuso.EventoSaida{IdentificadorEvento: identificadorVideoTeste, ChaveRoteamento: eventos.TipoVideoEnviado, Conteudo: []byte(`{}`)}
		if erro := NovoPublicadorEventos(publicador, slog.New(slog.DiscardHandler)).Publicar(context.Background(), evento); erro != nil {
			t.Fatal(erro)
		}
		if publicador.mensagem.Identificador != identificadorVideoTeste.String() || publicador.mensagem.ChaveRoteamento != eventos.TipoVideoEnviado || string(publicador.mensagem.Corpo) != `{}` {
			t.Fatalf("mensagem inesperada: %+v", publicador.mensagem)
		}
	})

	evento := casosdeuso.EventoSaida{IdentificadorEvento: identificadorVideoTeste, ChaveRoteamento: eventos.TipoVideoEnviado, Conteudo: []byte(`{}`)}
	erroBroker := errors.New("broker recusou")

	t.Run("deve devolver a falha e registra-la no log com o rastro do evento (RL21)", func(t *testing.T) {
		rastreamentoteste.GravarTrechos(t)
		contexto, trecho := rastreamento.IniciarTrecho(context.Background(), rastreamento.Interno, "envio", nil)
		defer trecho.Encerrar(false, nil)
		var log bytes.Buffer
		registrador := slog.New(rastreamento.NovoManipuladorLogs(slog.NewTextHandler(&log, nil)))
		erro := NovoPublicadorEventos(&publicadorTeste{erroDevolvido: erroBroker}, registrador).Publicar(contexto, evento)
		if !errors.Is(erro, ErroEventoNaoPublicado) || !errors.Is(erro, erroBroker) {
			t.Fatalf("erro inesperado: %v", erro)
		}
		for _, trechoEsperado := range []string{"idRastro=", identificadorVideoTeste.String(), "broker recusou"} {
			if !strings.Contains(log.String(), trechoEsperado) {
				t.Errorf("falta %q no log: %s", trechoEsperado, log.String())
			}
		}
	})

	t.Run("nao deve registrar a publicacao interrompida pelo encerramento", func(t *testing.T) {
		contextoEncerrado, cancelar := context.WithCancel(context.Background())
		cancelar()
		var log bytes.Buffer
		erro := NovoPublicadorEventos(&publicadorTeste{erroDevolvido: erroBroker}, slog.New(slog.NewTextHandler(&log, nil))).Publicar(contextoEncerrado, evento)
		if !errors.Is(erro, ErroEventoNaoPublicado) || log.Len() != 0 {
			t.Fatalf("erro=%v log=%s", erro, log.String())
		}
	})
}
