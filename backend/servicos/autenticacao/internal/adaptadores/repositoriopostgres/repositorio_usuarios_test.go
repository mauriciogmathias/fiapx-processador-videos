package repositoriopostgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/bancodedados/bancodetestes"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/migracoes"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
	migracoesautenticacao "github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/migracoes"
)

func montarRepositorioComMigracoes(t *testing.T) *RepositorioUsuariosPostgres {
	t.Helper()
	banco := bancodetestes.AbrirEmSchemaTemporario(t)
	migracoesLidas, erro := migracoes.LerMigracoes(migracoesautenticacao.Arquivos)
	if erro != nil {
		t.Fatalf("ler migracoes: %v", erro)
	}
	if erro := migracoes.AplicarMigracoes(context.Background(), banco, "autenticacao-teste", migracoesLidas); erro != nil {
		t.Fatalf("aplicar migracoes: %v", erro)
	}
	return NovoRepositorioUsuariosPostgres(banco)
}

func novoUsuario(nomeUsuario string, email string) dominio.Usuario {
	return dominio.Usuario{
		Identificador: uuid.NewV7(),
		NomeUsuario:   nomeUsuario,
		Email:         email,
		HashSenha:     "pbkdf2-sha256$1000$c2FsdA$aGFzaA",
		CriadoEm:      time.Date(2026, 12, 20, 15, 0, 0, 123456000, time.UTC),
	}
}

func TestRepositorioUsuariosPostgres(t *testing.T) {
	t.Run("deve gravar e buscar o usuario pelo nome com todos os campos", func(t *testing.T) {
		repositorio := montarRepositorioComMigracoes(t)
		usuario := novoUsuario("maria.silva", "Maria@Exemplo.com")
		if erro := repositorio.Inserir(context.Background(), usuario); erro != nil {
			t.Fatalf("inserir: %v", erro)
		}
		usuarioBuscado, erro := repositorio.BuscarPorNomeUsuario(context.Background(), "maria.silva")
		if erro != nil {
			t.Fatalf("buscar: %v", erro)
		}
		if usuarioBuscado != usuario {
			t.Fatalf("usuario diferente:\n gravado %+v\n buscado %+v", usuario, usuarioBuscado)
		}
	})

	t.Run("deve devolver usuario nao encontrado para nome inexistente", func(t *testing.T) {
		repositorio := montarRepositorioComMigracoes(t)
		if _, erro := repositorio.BuscarPorNomeUsuario(context.Background(), "ninguem"); !errors.Is(erro, dominio.ErroUsuarioNaoEncontrado) {
			t.Fatalf("esperava ErroUsuarioNaoEncontrado, recebeu %v", erro)
		}
	})

	t.Run("deve recusar nome de usuario repetido", func(t *testing.T) {
		repositorio := montarRepositorioComMigracoes(t)
		if erro := repositorio.Inserir(context.Background(), novoUsuario("maria.silva", "maria@exemplo.com")); erro != nil {
			t.Fatalf("inserir: %v", erro)
		}
		erro := repositorio.Inserir(context.Background(), novoUsuario("maria.silva", "outra@exemplo.com"))
		if !errors.Is(erro, dominio.ErroNomeUsuarioEmUso) {
			t.Fatalf("esperava ErroNomeUsuarioEmUso, recebeu %v", erro)
		}
	})

	t.Run("deve recusar e-mail repetido sem diferenciar maiusculas", func(t *testing.T) {
		repositorio := montarRepositorioComMigracoes(t)
		if erro := repositorio.Inserir(context.Background(), novoUsuario("maria.silva", "maria@exemplo.com")); erro != nil {
			t.Fatalf("inserir: %v", erro)
		}
		erro := repositorio.Inserir(context.Background(), novoUsuario("outra.maria", "MARIA@EXEMPLO.COM"))
		if !errors.Is(erro, dominio.ErroEmailEmUso) {
			t.Fatalf("esperava ErroEmailEmUso, recebeu %v", erro)
		}
	})

	t.Run("deve apontar o nome de usuario quando nome e e-mail ja existem", func(t *testing.T) {
		repositorio := montarRepositorioComMigracoes(t)
		if erro := repositorio.Inserir(context.Background(), novoUsuario("maria.silva", "maria@exemplo.com")); erro != nil {
			t.Fatalf("inserir: %v", erro)
		}
		erro := repositorio.Inserir(context.Background(), novoUsuario("maria.silva", "maria@exemplo.com"))
		if !errors.Is(erro, dominio.ErroNomeUsuarioEmUso) {
			t.Fatalf("esperava ErroNomeUsuarioEmUso, recebeu %v", erro)
		}
	})

	t.Run("deve aceitar so um de varios cadastros simultaneos com o mesmo nome", func(t *testing.T) {
		repositorio := montarRepositorioComMigracoes(t)
		const quantidadeCadastros = 5
		errosCadastros := make([]error, quantidadeCadastros)
		var grupoCadastros sync.WaitGroup
		for indiceCadastro := range quantidadeCadastros {
			grupoCadastros.Go(func() {
				errosCadastros[indiceCadastro] = repositorio.Inserir(context.Background(),
					novoUsuario("maria.silva", uuid.NewV7().String()+"@exemplo.com"))
			})
		}
		grupoCadastros.Wait()
		quantidadeAceitos := 0
		for _, erro := range errosCadastros {
			switch {
			case erro == nil:
				quantidadeAceitos++
			case !errors.Is(erro, dominio.ErroNomeUsuarioEmUso):
				t.Fatalf("erro inesperado: %v", erro)
			}
		}
		if quantidadeAceitos != 1 {
			t.Fatalf("esperava 1 cadastro aceito, recebeu %d", quantidadeAceitos)
		}
	})
}
