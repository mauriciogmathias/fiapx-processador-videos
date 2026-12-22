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

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/notificacao/internal/dominio"
)

const emailTeste = "maria@exemplo.com"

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
	var log bytes.Buffer
	tratador := NovoTratadorPedidosNotificacao(notificador, slog.New(slog.NewTextHandler(&log, nil)))
	return tratador.Tratar(context.Background(), mensageria.Entrega{Corpo: corpo, NumeroTentativa: 1}), log.String()
}

func TestTratarPedidoNotificacao(t *testing.T) {
	corpoValido := codificarEvento(t, eventos.TipoNotificacaoSolicitada, eventos.NotificacaoSolicitada{
		IdentificadorVideo: videoTeste, Email: emailTeste, NomeUsuario: "maria", NomeArquivo: "aula.mp4", Mensagem: "falhou",
	})
	esperada := dominio.Notificacao{
		IdentificadorVideo: videoTeste, EmailDestinatario: emailTeste, NomeUsuario: "maria", NomeArquivo: "aula.mp4", MensagemErro: "falhou",
	}
	casos := []struct {
		nome     string
		enviada  bool
		erro     error
		resposta mensageria.Resposta
	}{
		{"deve aceitar depois de enviar o e-mail", true, nil, mensageria.Aceitar},
		{"deve aceitar o pedido repetido de um video ja notificado", false, nil, mensageria.Aceitar},
		{"deve repetir marcando falha quando o SMTP ou o banco falha (RL09)", false, errors.New("smtp fora do ar"), mensageria.RepetirComFalha},
		{"deve descartar o pedido que nunca vai poder ser enviado", false, fmt.Errorf("%w: e-mail", dominio.ErroNotificacaoInvalida), mensageria.Descartar},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			notificador := &notificadorTeste{enviada: caso.enviada, erro: caso.erro}
			resposta, log := tratar(notificador, corpoValido)
			if resposta != caso.resposta || len(notificador.notificacoes) != 1 || notificador.notificacoes[0] != esperada {
				t.Fatalf("resposta=%v notificacoes=%+v", resposta, notificador.notificacoes)
			}
			if !strings.Contains(log, videoTeste.String()) || strings.Contains(log, emailTeste) {
				t.Fatalf("o log devia identificar o video, sem o e-mail: %q", log)
			}
			if notificador.tempoRestante <= 0 || notificador.tempoRestante > tempoMaximoTratamento {
				t.Fatalf("tempo restante inesperado: %s", notificador.tempoRestante)
			}
		})
	}
}

func TestTratarMensagemInvalida(t *testing.T) {
	casos := map[string][]byte{
		"deve descartar um JSON invalido":                 []byte("{"),
		"deve descartar um tipo de evento de outra fila":  codificarEvento(t, eventos.TipoVideoFalhou, eventos.NotificacaoSolicitada{IdentificadorVideo: videoTeste}),
		"deve descartar um evento com o conteudo trocado": codificarEvento(t, eventos.TipoNotificacaoSolicitada, []string{"lista"}),
	}
	for nome, corpo := range casos {
		t.Run(nome, func(t *testing.T) {
			notificador := &notificadorTeste{}
			if resposta, _ := tratar(notificador, corpo); resposta != mensageria.Descartar || len(notificador.notificacoes) != 0 {
				t.Fatalf("resposta=%v notificacoes=%+v", resposta, notificador.notificacoes)
			}
		})
	}
}
