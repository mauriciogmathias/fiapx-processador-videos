package publicadorlinksenha

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/mensageria"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

type publicadorFalso struct {
	erroForcado  error
	mensagem     mensageria.Mensagem
	temPrazo     bool
	erroContexto error
}

func (publicador *publicadorFalso) Publicar(contexto context.Context, mensagem mensageria.Mensagem) error {
	publicador.mensagem = mensagem
	_, publicador.temPrazo = contexto.Deadline()
	publicador.erroContexto = contexto.Err()
	return publicador.erroForcado
}

func TestPublicarLink(t *testing.T) {
	agora := time.Date(2026, time.December, 22, 17, 0, 0, 0, time.UTC)
	expiraEm := agora.Add(30 * time.Minute)
	maria := dominio.Usuario{NomeUsuario: "maria.silva", Email: "maria@exemplo.com", HashSenha: "nunca-sai"}
	publicarCom := func(contexto context.Context, publicador *publicadorFalso) error {
		return NovoPublicadorLinkSenha(publicador, "https://fiapx.example", func() time.Time { return agora }).PublicarLink(contexto, maria, "CODIGO", expiraEm)
	}
	publicar := func(publicador *publicadorFalso) error { return publicarCom(context.Background(), publicador) }

	t.Run("deve pedir o e-mail com o link da pagina e o codigo depois do #", func(t *testing.T) {
		publicador := &publicadorFalso{}
		if erro := publicar(publicador); erro != nil {
			t.Fatal(erro)
		}
		envelope, erro := eventos.Decodificar(publicador.mensagem.Corpo)
		if erro != nil {
			t.Fatal(erro)
		}
		var solicitada eventos.SenhaNovaSolicitada
		if erro := envelope.LerDados(&solicitada); erro != nil {
			t.Fatal(erro)
		}
		esperada := eventos.SenhaNovaSolicitada{
			IdentificadorPedido: envelope.IdentificadorEvento, Email: maria.Email, NomeUsuario: maria.NomeUsuario,
			Link: "https://fiapx.example/#/nova-senha/CODIGO", ExpiraEm: expiraEm,
		}
		if solicitada != esperada || envelope.Tipo != eventos.TipoSenhaNovaSolicitada {
			t.Fatalf("pedido inesperado: %+v", solicitada)
		}
		if publicador.mensagem.ChaveRoteamento != eventos.TipoSenhaNovaSolicitada || publicador.mensagem.Identificador != envelope.IdentificadorEvento.String() || !publicador.temPrazo {
			t.Fatalf("mensagem inesperada: %+v", publicador.mensagem)
		}
	})

	t.Run("deve terminar a publicacao, com prazo, mesmo se a pessoa fechar a pagina", func(t *testing.T) {
		contextoCancelado, cancelar := context.WithCancel(context.Background())
		cancelar()
		publicador := &publicadorFalso{}
		if erro := publicarCom(contextoCancelado, publicador); erro != nil || publicador.erroContexto != nil || !publicador.temPrazo {
			t.Fatalf("erro=%v contexto=%v temPrazo=%v", erro, publicador.erroContexto, publicador.temPrazo)
		}
	})

	t.Run("deve repassar a falha da publicacao", func(t *testing.T) {
		publicador := &publicadorFalso{erroForcado: errors.New("rabbitmq fora do ar")}
		if erro := publicar(publicador); !errors.Is(erro, publicador.erroForcado) {
			t.Fatalf("esperava a falha da publicacao, recebeu %v", erro)
		}
	})
}
