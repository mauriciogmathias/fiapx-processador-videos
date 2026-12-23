package repositoriopostgres

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

const novoHashSenhaTeste = "pbkdf2-sha256$1000$c2FsdA$bm92bw"

type cenarioRecuperacoes struct {
	usuarios     *RepositorioUsuariosPostgres
	recuperacoes *RepositorioRecuperacoesSenhaPostgres
	maria        dominio.Usuario
	agora        time.Time
}

func montarCenarioRecuperacoes(t *testing.T) cenarioRecuperacoes {
	t.Helper()
	usuarios := montarRepositorioComMigracoes(t)
	cenario := cenarioRecuperacoes{
		usuarios: usuarios, recuperacoes: NovoRepositorioRecuperacoesSenhaPostgres(usuarios.banco),
		maria: novoUsuario("maria.silva", "maria@exemplo.com"), agora: time.Date(2026, time.December, 22, 17, 0, 0, 0, time.UTC),
	}
	for _, usuario := range []dominio.Usuario{cenario.maria, novoUsuario("joao", "joao@exemplo.com")} {
		if erro := usuarios.Inserir(context.Background(), usuario); erro != nil {
			t.Fatalf("inserir: %v", erro)
		}
	}
	return cenario
}

func (cenario cenarioRecuperacoes) salvarPedido(t *testing.T) string {
	t.Helper()
	recuperacao, _ := dominio.NovaRecuperacaoSenha(cenario.maria.Identificador, time.Minute, cenario.agora)
	if erro := cenario.recuperacoes.Salvar(context.Background(), recuperacao); erro != nil {
		t.Fatalf("salvar: %v", erro)
	}
	return recuperacao.HashCodigo
}

func (cenario cenarioRecuperacoes) verificarHashSenha(t *testing.T, nomeUsuario string, esperado string) {
	t.Helper()
	usuario, erro := cenario.usuarios.BuscarPorNomeUsuario(context.Background(), nomeUsuario)
	if erro != nil || usuario.HashSenha != esperado {
		t.Fatalf("hash de %s inesperado: %s (erro %v)", nomeUsuario, usuario.HashSenha, erro)
	}
}

func TestRepositorioRecuperacoesSenhaPostgres(t *testing.T) {
	contexto := context.Background()

	t.Run("deve trocar so a senha do dono do link, uma unica vez", func(t *testing.T) {
		cenario := montarCenarioRecuperacoes(t)
		hashCodigo := cenario.salvarPedido(t)
		if erro := cenario.recuperacoes.RedefinirSenha(contexto, hashCodigo, novoHashSenhaTeste, cenario.agora); erro != nil {
			t.Fatal(erro)
		}
		cenario.verificarHashSenha(t, "maria.silva", novoHashSenhaTeste)
		cenario.verificarHashSenha(t, "joao", cenario.maria.HashSenha)
		if erro := cenario.recuperacoes.RedefinirSenha(contexto, hashCodigo, "outro", cenario.agora); !errors.Is(erro, dominio.ErroLinkSenhaInvalido) {
			t.Fatalf("esperava ErroLinkSenhaInvalido, recebeu %v", erro)
		}
	})

	t.Run("deve recusar o link vencido sem trocar a senha", func(t *testing.T) {
		cenario := montarCenarioRecuperacoes(t)
		hashCodigo := cenario.salvarPedido(t)
		if erro := cenario.recuperacoes.RedefinirSenha(contexto, hashCodigo, novoHashSenhaTeste, cenario.agora.Add(time.Minute)); !errors.Is(erro, dominio.ErroLinkSenhaInvalido) {
			t.Fatalf("esperava ErroLinkSenhaInvalido, recebeu %v", erro)
		}
		cenario.verificarHashSenha(t, "maria.silva", cenario.maria.HashSenha)
	})

	t.Run("deve substituir o pedido anterior do mesmo usuario", func(t *testing.T) {
		cenario := montarCenarioRecuperacoes(t)
		primeiroHash, segundoHash := cenario.salvarPedido(t), cenario.salvarPedido(t)
		if erro := cenario.recuperacoes.RedefinirSenha(contexto, primeiroHash, novoHashSenhaTeste, cenario.agora); !errors.Is(erro, dominio.ErroLinkSenhaInvalido) {
			t.Fatalf("o primeiro link devia estar cancelado, recebeu %v", erro)
		}
		if erro := cenario.recuperacoes.RedefinirSenha(contexto, segundoHash, novoHashSenhaTeste, cenario.agora); erro != nil {
			t.Fatalf("o segundo link devia valer: %v", erro)
		}
	})

	t.Run("deve aceitar so um de varios usos simultaneos do mesmo link", func(t *testing.T) {
		cenario := montarCenarioRecuperacoes(t)
		hashCodigo := cenario.salvarPedido(t)
		var quantidadeTrocas atomic.Int32
		var grupoUsos sync.WaitGroup
		for range 5 {
			grupoUsos.Go(func() {
				switch erro := cenario.recuperacoes.RedefinirSenha(contexto, hashCodigo, novoHashSenhaTeste, cenario.agora); {
				case erro == nil:
					quantidadeTrocas.Add(1)
				case !errors.Is(erro, dominio.ErroLinkSenhaInvalido):
					t.Errorf("erro inesperado: %v", erro)
				}
			})
		}
		grupoUsos.Wait()
		if quantidadeTrocas.Load() != 1 {
			t.Fatalf("esperava 1 troca, houve %d", quantidadeTrocas.Load())
		}
	})
}

func TestBuscarPorEmail(t *testing.T) {
	t.Run("deve encontrar o usuario sem diferenciar maiusculas", func(t *testing.T) {
		cenario := montarCenarioRecuperacoes(t)
		if usuario, erro := cenario.usuarios.BuscarPorEmail(context.Background(), "MARIA@Exemplo.com"); erro != nil || usuario != cenario.maria {
			t.Fatalf("usuario=%+v erro=%v", usuario, erro)
		}
	})

	t.Run("deve devolver usuario nao encontrado para e-mail sem conta", func(t *testing.T) {
		cenario := montarCenarioRecuperacoes(t)
		if _, erro := cenario.usuarios.BuscarPorEmail(context.Background(), "ninguem@exemplo.com"); !errors.Is(erro, dominio.ErroUsuarioNaoEncontrado) {
			t.Fatalf("esperava ErroUsuarioNaoEncontrado, recebeu %v", erro)
		}
	})
}
