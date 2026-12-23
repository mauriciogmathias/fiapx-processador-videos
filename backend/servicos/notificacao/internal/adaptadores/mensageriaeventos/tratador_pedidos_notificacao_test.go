package mensageriaeventos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/notificacao/internal/dominio"
)

const (
	emailTeste = "maria@exemplo.com"
	linkTeste  = "http://localhost:8080/#/nova-senha/CODIGO"
	linkPagina = "http://localhost:8080/#/videos"
)

var videoTeste = uuid.MustParse("0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f")

type notificadorTeste struct {
	enviada       bool
	erro          error
	notificacoes  []dominio.Notificacao
	tempoRestante time.Duration
}

func (notificador *notificadorTeste) Executar(contexto context.Context, notificacao dominio.Notificacao) (bool, error) {
	notificador.notificacoes = append(notificador.notificacoes, notificacao)
	if prazo, definido := contexto.Deadline(); definido {
		notificador.tempoRestante = time.Until(prazo)
	}
	return notificador.enviada, notificador.erro
}

func codificarEvento(t *testing.T, tipo string, conteudoEvento any) []byte {
	t.Helper()
	corpo, erro := eventos.Codificar(uuid.NewV7(), tipo, time.Now(), conteudoEvento)
	if erro != nil {
		t.Fatal(erro)
	}
	return corpo
}

func tratar(notificador *notificadorTeste, corpo []byte) (mensageria.Resposta, string) {
	return tratarComMetricas(notificador, corpo, metricas.NovoRegistro())
}

func tratarComMetricas(notificador *notificadorTeste, corpo []byte, registroMetricas *metricas.Registro) (mensageria.Resposta, string) {
	var log bytes.Buffer
	tratador := NovoTratadorPedidosNotificacao(notificador, "http://localhost:8080", NovasMetricasNotificacao(registroMetricas), slog.New(slog.NewTextHandler(&log, nil)))
	return tratador.Tratar(context.Background(), mensageria.Entrega{Corpo: corpo, NumeroTentativa: 1}), log.String()
}

func TestTratarPedidoNotificacao(t *testing.T) {
	corpoValido := codificarEvento(t, eventos.TipoNotificacaoSolicitada, eventos.NotificacaoSolicitada{
		IdentificadorVideo: videoTeste, Email: emailTeste, NomeUsuario: "maria", NomeArquivo: "aula.mp4", Status: dominio.StatusErro, Mensagem: "falhou",
	})
	esperada := dominio.NotificacaoVideo{
		IdentificadorVideo: videoTeste, EmailDestinatario: emailTeste, NomeUsuario: "maria", NomeArquivo: "aula.mp4", Status: dominio.StatusErro, MensagemErro: "falhou", LinkPagina: linkPagina,
	}
	casos := []struct {
		nome      string
		enviada   bool
		erro      error
		resposta  mensageria.Resposta
		resultado string
	}{
		{"deve aceitar depois de enviar o e-mail", true, nil, mensageria.Aceitar, "enviada"},
		{"deve aceitar o pedido repetido de um video ja notificado", false, nil, mensageria.Aceitar, "repetida"},
		{"deve repetir marcando falha quando o SMTP ou o banco falha (RL09)", false, errors.New("smtp fora do ar"), mensageria.RepetirComFalha, "falha_temporaria"},
		{"deve descartar o pedido que nunca vai poder ser enviado", false, fmt.Errorf("%w: e-mail", dominio.ErroNotificacaoInvalida), mensageria.Descartar, "invalida"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			notificador := &notificadorTeste{enviada: caso.enviada, erro: caso.erro}
			registroMetricas := metricas.NovoRegistro()
			resposta, log := tratarComMetricas(notificador, corpoValido, registroMetricas)
			if resposta != caso.resposta || len(notificador.notificacoes) != 1 || notificador.notificacoes[0] != esperada {
				t.Fatalf("resposta=%v notificacoes=%+v", resposta, notificador.notificacoes)
			}
			if !strings.Contains(log, videoTeste.String()) || strings.Contains(log, emailTeste) {
				t.Fatalf("o log devia identificar o video, sem o e-mail: %q", log)
			}
			if notificador.tempoRestante <= 0 || notificador.tempoRestante > tempoMaximoTratamento {
				t.Fatalf("tempo restante inesperado: %s", notificador.tempoRestante)
			}
			conferirMetricas(t, registroMetricas, caso.resultado)
		})
	}
}

// conferirMetricas espera 1 no resultado do caso e 0 nos outros.
func conferirMetricas(t *testing.T, registroMetricas *metricas.Registro, resultadoEsperado string) {
	t.Helper()
	gravador := httptest.NewRecorder()
	registroMetricas.NovoManipulador(slog.New(slog.DiscardHandler))(gravador, httptest.NewRequest(http.MethodGet, "/metricas", nil))
	for _, resultado := range []string{"enviada", "repetida", "invalida", "falha_temporaria"} {
		quantidade := 0
		if resultado == resultadoEsperado {
			quantidade = 1
		}
		linha := fmt.Sprintf("fiapx_notificacoes_total{resultado=%q,tipo=\"notificacao.solicitada\"} %d\n", resultado, quantidade)
		if !strings.Contains(gravador.Body.String(), linha) {
			t.Fatalf("falta %q em:\n%s", linha, gravador.Body.String())
		}
	}
}

func TestLerPedido(t *testing.T) {
	disponivelAte := time.Date(2026, time.December, 29, 13, 0, 0, 0, time.UTC)
	esperada := dominio.NotificacaoVideo{IdentificadorVideo: videoTeste, EmailDestinatario: emailTeste, NomeUsuario: "maria", NomeArquivo: "aula.mp4", LinkPagina: linkPagina}

	t.Run("deve levar os frames e o prazo do video concluido (RL19)", func(t *testing.T) {
		esperada := esperada
		esperada.Status, esperada.QuantidadeFrames, esperada.DisponivelAte = dominio.StatusConcluido, 245, disponivelAte
		verificarNotificacaoLida(t, codificarEvento(t, eventos.TipoNotificacaoSolicitada, eventos.NotificacaoSolicitada{
			IdentificadorVideo: videoTeste, Email: emailTeste, NomeUsuario: "maria", NomeArquivo: "aula.mp4",
			Status: dominio.StatusConcluido, QuantidadeFrames: 245, DisponivelAte: disponivelAte,
		}), esperada)
	})

	t.Run("deve ler o pedido do link de senha nova (RL20)", func(t *testing.T) {
		expiraEm := time.Date(2026, time.December, 22, 13, 30, 0, 0, time.UTC)
		verificarNotificacaoLida(t, codificarEvento(t, eventos.TipoSenhaNovaSolicitada, eventos.SenhaNovaSolicitada{
			IdentificadorPedido: videoTeste, Email: emailTeste, NomeUsuario: "maria", Link: linkTeste, ExpiraEm: expiraEm,
		}), dominio.NotificacaoSenha{
			IdentificadorPedido: videoTeste, EmailDestinatario: emailTeste, NomeUsuario: "maria", Link: linkTeste, ExpiraEm: expiraEm,
		})
	})

	t.Run("deve tratar como ERRO o pedido antigo, sem status (RF05)", func(t *testing.T) {
		esperada := esperada
		esperada.Status, esperada.MensagemErro = dominio.StatusErro, "falhou"
		verificarNotificacaoLida(t, []byte(`{"idEvento":"0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f","tipo":"notificacao.solicitada","versao":1,"ocorridoEm":"2026-12-22T13:00:00Z",`+
			`"dados":{"idVideo":"0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f","email":"maria@exemplo.com","nomeUsuario":"maria","nomeArquivo":"aula.mp4","mensagem":"falhou"}}`), esperada)
	})
}

func verificarNotificacaoLida(t *testing.T, corpo []byte, esperada dominio.Notificacao) {
	t.Helper()
	notificador := &notificadorTeste{enviada: true}
	resposta, log := tratar(notificador, corpo)
	if strings.Contains(log, linkTeste) {
		t.Errorf("o link da acesso a conta e nao pode ir para o log: %s", log)
	}
	if resposta != mensageria.Aceitar || len(notificador.notificacoes) != 1 || notificador.notificacoes[0] != esperada {
		t.Fatalf("resposta=%v notificacoes=%+v", resposta, notificador.notificacoes)
	}
}

func TestTratarMensagemInvalida(t *testing.T) {
	casos := map[string][]byte{
		"deve descartar um JSON invalido":                               []byte("{"),
		"deve descartar um tipo de evento de outra fila":                codificarEvento(t, eventos.TipoVideoFalhou, eventos.NotificacaoSolicitada{IdentificadorVideo: videoTeste}),
		"deve descartar um pedido de senha com um campo de tipo errado": codificarEvento(t, eventos.TipoSenhaNovaSolicitada, map[string]any{"link": linkTeste, "expiraEm": 1}),
		"deve descartar um evento com o conteudo trocado":               codificarEvento(t, eventos.TipoNotificacaoSolicitada, []string{"lista"}),
	}
	for nome, corpo := range casos {
		t.Run(nome, func(t *testing.T) {
			notificador := &notificadorTeste{}
			resposta, log := tratar(notificador, corpo)
			if resposta != mensageria.Descartar || len(notificador.notificacoes) != 0 || strings.Contains(log, linkTeste) {
				t.Fatalf("resposta=%v notificacoes=%+v log=%s", resposta, notificador.notificacoes, log)
			}
		})
	}
}
