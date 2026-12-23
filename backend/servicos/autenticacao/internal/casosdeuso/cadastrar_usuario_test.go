package casosdeuso

import (
	"context"
	"errors"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

func pedidoCadastroValido() PedidoCadastro {
	return PedidoCadastro{NomeUsuario: "maria.silva", Email: "maria@exemplo.com", Senha: "uma frase longa"}
}

func TestCadastrarUsuario(t *testing.T) {
	t.Run("deve gravar o usuario com UUID v7, hash da senha e data de criacao em UTC", func(t *testing.T) {
		repositorio := novoRepositorioEmMemoria()
		cadastrarUsuario := NovoCadastrarUsuario(repositorio, &servicoSenhasFalso{}, relogioFixo)

		usuario, erro := cadastrarUsuario.Executar(context.Background(), pedidoCadastroValido())
		if erro != nil {
			t.Fatalf("cadastrar: %v", erro)
		}
		// A versao do UUID fica nos 4 bits mais altos do byte 6 (RFC 9562).
		if versaoUuid := usuario.Identificador[6] >> 4; versaoUuid != 7 {
			t.Fatalf("esperava UUID v7, recebeu versao %d", versaoUuid)
		}
		if usuario.HashSenha != prefixoHashFalso+"uma frase longa" {
			t.Fatalf("a senha nao passou pelo servico de senhas: %s", usuario.HashSenha)
		}
		if !usuario.CriadoEm.Equal(momentoFixo) || usuario.CriadoEm.Location().String() != "UTC" {
			t.Fatalf("data de criacao inesperada: %v", usuario.CriadoEm)
		}
		if repositorio.usuariosPorNome["maria.silva"] != usuario {
			t.Fatal("o usuario devolvido nao e o gravado")
		}
	})

	t.Run("deve recusar nome de usuario repetido", func(t *testing.T) {
		cadastrarUsuario := NovoCadastrarUsuario(novoRepositorioEmMemoria(), &servicoSenhasFalso{}, relogioFixo)
		if _, erro := cadastrarUsuario.Executar(context.Background(), pedidoCadastroValido()); erro != nil {
			t.Fatalf("primeiro cadastro: %v", erro)
		}
		pedidoRepetido := pedidoCadastroValido()
		pedidoRepetido.Email = "outro@exemplo.com"
		if _, erro := cadastrarUsuario.Executar(context.Background(), pedidoRepetido); !errors.Is(erro, dominio.ErroNomeUsuarioEmUso) {
			t.Fatalf("esperava ErroNomeUsuarioEmUso, recebeu %v", erro)
		}
	})

	t.Run("deve recusar e-mail repetido mesmo com outras maiusculas", func(t *testing.T) {
		cadastrarUsuario := NovoCadastrarUsuario(novoRepositorioEmMemoria(), &servicoSenhasFalso{}, relogioFixo)
		if _, erro := cadastrarUsuario.Executar(context.Background(), pedidoCadastroValido()); erro != nil {
			t.Fatalf("primeiro cadastro: %v", erro)
		}
		pedidoRepetido := pedidoCadastroValido()
		pedidoRepetido.NomeUsuario = "outra.maria"
		pedidoRepetido.Email = "MARIA@Exemplo.com"
		if _, erro := cadastrarUsuario.Executar(context.Background(), pedidoRepetido); !errors.Is(erro, dominio.ErroEmailEmUso) {
			t.Fatalf("esperava ErroEmailEmUso, recebeu %v", erro)
		}
	})

	casosCampoInvalido := []struct {
		descricao    string
		alterar      func(pedido *PedidoCadastro)
		erroEsperado error
	}{
		{"deve recusar nome de usuario invalido antes de gravar", func(pedido *PedidoCadastro) { pedido.NomeUsuario = "Maria" }, dominio.ErroNomeUsuarioInvalido},
		{"deve recusar e-mail invalido antes de gravar", func(pedido *PedidoCadastro) { pedido.Email = "maria" }, dominio.ErroEmailInvalido},
		{"deve recusar senha curta antes de gravar", func(pedido *PedidoCadastro) { pedido.Senha = "curta" }, dominio.ErroSenhaInvalida},
		{"deve apontar o nome de usuario quando todos os campos estao invalidos", func(pedido *PedidoCadastro) { *pedido = PedidoCadastro{} }, dominio.ErroNomeUsuarioInvalido},
	}
	for _, caso := range casosCampoInvalido {
		t.Run(caso.descricao, func(t *testing.T) {
			repositorio := novoRepositorioEmMemoria()
			cadastrarUsuario := NovoCadastrarUsuario(repositorio, &servicoSenhasFalso{}, relogioFixo)
			pedido := pedidoCadastroValido()
			caso.alterar(&pedido)
			if _, erro := cadastrarUsuario.Executar(context.Background(), pedido); !errors.Is(erro, caso.erroEsperado) {
				t.Fatalf("esperava %v, recebeu %v", caso.erroEsperado, erro)
			}
			if len(repositorio.usuariosPorNome) != 0 {
				t.Fatal("nao deveria gravar o usuario")
			}
		})
	}

	t.Run("deve repassar a falha do banco sem confundir com usuario repetido", func(t *testing.T) {
		repositorio := novoRepositorioEmMemoria()
		repositorio.erroForcado = erroBancoIndisponivel
		cadastrarUsuario := NovoCadastrarUsuario(repositorio, &servicoSenhasFalso{}, relogioFixo)
		_, erro := cadastrarUsuario.Executar(context.Background(), pedidoCadastroValido())
		if !errors.Is(erro, erroBancoIndisponivel) || errors.Is(erro, dominio.ErroNomeUsuarioEmUso) {
			t.Fatalf("esperava a falha do banco, recebeu %v", erro)
		}
	})
}
