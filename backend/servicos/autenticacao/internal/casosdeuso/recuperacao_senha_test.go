package casosdeuso

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

const validadeLinkTeste = 30 * time.Minute

type linkPublicado struct {
	usuario  dominio.Usuario
	codigo   string
	expiraEm time.Time
}

type publicadorLinkFalso struct {
	erroForcado error
	links       []linkPublicado
}

func (publicador *publicadorLinkFalso) PublicarLink(_ context.Context, usuario dominio.Usuario, codigo string, expiraEm time.Time) error {
	if publicador.erroForcado != nil {
		return publicador.erroForcado
	}
	publicador.links = append(publicador.links, linkPublicado{usuario: usuario, codigo: codigo, expiraEm: expiraEm})
	return nil
}

type cenarioRecuperacao struct {
	repositorio *repositorioEmMemoria
	publicador  *publicadorLinkFalso
	pedir       *PedirRecuperacaoSenha
	redefinir   *RedefinirSenha
	agora       time.Time
}

func montarCenarioRecuperacaoComMaria(t *testing.T) *cenarioRecuperacao {
	t.Helper()
	cenario := &cenarioRecuperacao{repositorio: novoRepositorioEmMemoria(), publicador: &publicadorLinkFalso{}, agora: momentoFixo}
	servicoSenhas := &servicoSenhasFalso{}
	if _, erro := NovoCadastrarUsuario(cenario.repositorio, servicoSenhas, &emissorTokenFalso{}, relogioFixo).Executar(context.Background(), pedidoCadastroValido()); erro != nil {
		t.Fatalf("cadastrar maria: %v", erro)
	}
	obterAgora := func() time.Time { return cenario.agora }
	cenario.pedir = NovoPedirRecuperacaoSenha(cenario.repositorio, cenario.repositorio, cenario.publicador, validadeLinkTeste, obterAgora)
	cenario.redefinir = NovoRedefinirSenha(cenario.repositorio, servicoSenhas, obterAgora)
	return cenario
}

func (cenario *cenarioRecuperacao) pedirCodigo(t *testing.T) string {
	t.Helper()
	if erro := cenario.pedir.Executar(context.Background(), "maria@exemplo.com"); erro != nil {
		t.Fatalf("pedir a recuperacao: %v", erro)
	}
	return cenario.publicador.links[len(cenario.publicador.links)-1].codigo
}

func (cenario *cenarioRecuperacao) hashSenhaMaria() string {
	return cenario.repositorio.usuariosPorNome["maria.silva"].HashSenha
}

func TestPedirRecuperacaoSenha(t *testing.T) {
	t.Run("deve mandar o link ao e-mail do cadastro, mesmo digitado em maiusculas (RL20)", func(t *testing.T) {
		cenario := montarCenarioRecuperacaoComMaria(t)
		if erro := cenario.pedir.Executar(context.Background(), "MARIA@EXEMPLO.COM"); erro != nil {
			t.Fatal(erro)
		}
		if len(cenario.publicador.links) != 1 {
			t.Fatalf("esperava 1 link, recebeu %d", len(cenario.publicador.links))
		}
		link := cenario.publicador.links[0]
		if link.usuario.Email != "maria@exemplo.com" || !link.expiraEm.Equal(momentoFixo.Add(validadeLinkTeste)) || link.codigo == "" {
			t.Fatalf("link inesperado: %+v", link)
		}
	})

	t.Run("nao deve revelar que o e-mail nao tem conta", func(t *testing.T) {
		cenario := montarCenarioRecuperacaoComMaria(t)
		if erro := cenario.pedir.Executar(context.Background(), "ninguem@exemplo.com"); erro != nil || len(cenario.publicador.links) != 0 {
			t.Fatalf("erro=%v links=%d", erro, len(cenario.publicador.links))
		}
	})

	t.Run("deve recusar um e-mail invalido", func(t *testing.T) {
		cenario := montarCenarioRecuperacaoComMaria(t)
		if erro := cenario.pedir.Executar(context.Background(), "sem arroba"); !errors.Is(erro, dominio.ErroEmailInvalido) {
			t.Fatalf("esperava ErroEmailInvalido, recebeu %v", erro)
		}
	})

	t.Run("deve avisar quando o e-mail nao pode ser pedido, guardando a causa", func(t *testing.T) {
		cenario := montarCenarioRecuperacaoComMaria(t)
		cenario.publicador.erroForcado = errors.New("rabbitmq fora do ar")
		erro := cenario.pedir.Executar(context.Background(), "maria@exemplo.com")
		if !errors.Is(erro, ErroEnvioLinkIndisponivel) || !errors.Is(erro, cenario.publicador.erroForcado) {
			t.Fatalf("esperava ErroEnvioLinkIndisponivel com a causa, recebeu %v", erro)
		}
	})

	t.Run("deve repassar a falha do banco", func(t *testing.T) {
		cenario := montarCenarioRecuperacaoComMaria(t)
		cenario.repositorio.erroForcado = erroBancoIndisponivel
		if erro := cenario.pedir.Executar(context.Background(), "maria@exemplo.com"); !errors.Is(erro, erroBancoIndisponivel) {
			t.Fatalf("esperava a falha do banco, recebeu %v", erro)
		}
	})
}

func TestRedefinirSenha(t *testing.T) {
	contexto := context.Background()

	t.Run("deve trocar a senha uma unica vez por link (RL20)", func(t *testing.T) {
		cenario := montarCenarioRecuperacaoComMaria(t)
		codigo := cenario.pedirCodigo(t)
		if erro := cenario.redefinir.Executar(contexto, codigo, "outra frase longa"); erro != nil {
			t.Fatal(erro)
		}
		if erro := cenario.redefinir.Executar(contexto, codigo, "terceira frase longa"); !errors.Is(erro, dominio.ErroLinkSenhaInvalido) {
			t.Fatalf("esperava ErroLinkSenhaInvalido no segundo uso, recebeu %v", erro)
		}
		if cenario.hashSenhaMaria() != prefixoHashFalso+"outra frase longa" {
			t.Fatalf("senha inesperada: %s", cenario.hashSenhaMaria())
		}
	})

	t.Run("deve valer so o ultimo link pedido", func(t *testing.T) {
		cenario := montarCenarioRecuperacaoComMaria(t)
		primeiroCodigo, segundoCodigo := cenario.pedirCodigo(t), cenario.pedirCodigo(t)
		if erro := cenario.redefinir.Executar(contexto, primeiroCodigo, "outra frase longa"); !errors.Is(erro, dominio.ErroLinkSenhaInvalido) {
			t.Fatalf("o primeiro link devia estar cancelado, recebeu %v", erro)
		}
		if erro := cenario.redefinir.Executar(contexto, segundoCodigo, "outra frase longa"); erro != nil {
			t.Fatalf("o segundo link devia valer: %v", erro)
		}
	})

	t.Run("deve recusar o link no instante em que ele vence", func(t *testing.T) {
		cenario := montarCenarioRecuperacaoComMaria(t)
		codigo := cenario.pedirCodigo(t)
		cenario.agora = momentoFixo.Add(validadeLinkTeste)
		if erro := cenario.redefinir.Executar(contexto, codigo, "outra frase longa"); !errors.Is(erro, dominio.ErroLinkSenhaInvalido) {
			t.Fatalf("esperava ErroLinkSenhaInvalido, recebeu %v", erro)
		}
	})

	t.Run("nao deve gastar o link com uma senha invalida", func(t *testing.T) {
		cenario := montarCenarioRecuperacaoComMaria(t)
		codigo := cenario.pedirCodigo(t)
		if erro := cenario.redefinir.Executar(contexto, codigo, "curta"); !errors.Is(erro, dominio.ErroSenhaInvalida) {
			t.Fatalf("esperava ErroSenhaInvalida, recebeu %v", erro)
		}
		if erro := cenario.redefinir.Executar(contexto, codigo, "outra frase longa"); erro != nil {
			t.Fatalf("o link devia continuar valendo: %v", erro)
		}
	})

	t.Run("deve repassar a falha do banco", func(t *testing.T) {
		cenario := montarCenarioRecuperacaoComMaria(t)
		codigo := cenario.pedirCodigo(t)
		cenario.repositorio.erroForcado = erroBancoIndisponivel
		if erro := cenario.redefinir.Executar(contexto, codigo, "outra frase longa"); !errors.Is(erro, erroBancoIndisponivel) {
			t.Fatalf("esperava a falha do banco, recebeu %v", erro)
		}
	})
}
