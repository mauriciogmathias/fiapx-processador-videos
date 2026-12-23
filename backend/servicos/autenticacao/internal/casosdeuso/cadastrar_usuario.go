package casosdeuso

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

type PedidoCadastro struct {
	NomeUsuario string
	Email       string
	Senha       string
}

// CadastrarUsuario atende RL01: cria a conta com nome de usuario e e-mail unicos.
type CadastrarUsuario struct {
	repositorioUsuarios dominio.RepositorioUsuarios
	servicoSenhas       ServicoSenhas
	obterAgora          func() time.Time
}

func NovoCadastrarUsuario(repositorioUsuarios dominio.RepositorioUsuarios, servicoSenhas ServicoSenhas, obterAgora func() time.Time) *CadastrarUsuario {
	return &CadastrarUsuario{repositorioUsuarios: repositorioUsuarios, servicoSenhas: servicoSenhas, obterAgora: obterAgora}
}

func (cadastrarUsuario *CadastrarUsuario) Executar(contexto context.Context, pedido PedidoCadastro) (dominio.Usuario, error) {
	if erro := validarPedidoCadastro(pedido); erro != nil {
		return dominio.Usuario{}, erro
	}
	hashSenha, erro := cadastrarUsuario.servicoSenhas.GerarHash(pedido.Senha)
	if erro != nil {
		return dominio.Usuario{}, fmt.Errorf("gerar hash da senha: %w", erro)
	}
	usuario := dominio.Usuario{
		Identificador: uuid.NewV7(),
		NomeUsuario:   pedido.NomeUsuario,
		Email:         pedido.Email,
		HashSenha:     hashSenha,
		CriadoEm:      cadastrarUsuario.obterAgora().UTC(),
	}
	if erro := cadastrarUsuario.repositorioUsuarios.Inserir(contexto, usuario); erro != nil {
		if errors.Is(erro, dominio.ErroNomeUsuarioEmUso) || errors.Is(erro, dominio.ErroEmailEmUso) {
			return dominio.Usuario{}, erro
		}
		return dominio.Usuario{}, fmt.Errorf("inserir usuario: %w", erro)
	}
	return usuario, nil
}

// validarPedidoCadastro confere os campos na ordem do formulario, para a pagina apontar o
// primeiro campo com problema.
func validarPedidoCadastro(pedido PedidoCadastro) error {
	if erro := dominio.ValidarNomeUsuario(pedido.NomeUsuario); erro != nil {
		return erro
	}
	if erro := dominio.ValidarEmail(pedido.Email); erro != nil {
		return erro
	}
	return dominio.ValidarSenha(pedido.Senha)
}
