package casosdeuso

import (
	"context"
	"errors"
	"fmt"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

// senhaDoHashFicticio so serve para calcular um hash na inicializacao; ninguem faz login com ela,
// porque o hash ficticio so e comparado quando o usuario nao existe.
const senhaDoHashFicticio = "hash ficticio para igualar o tempo do login"

// AutenticarUsuario atende RL02: login por nome de usuario e senha, devolvendo o token.
type AutenticarUsuario struct {
	repositorioUsuarios dominio.RepositorioUsuarios
	servicoSenhas       ServicoSenhas
	emissorToken        EmissorToken
	hashFicticio        string
}

// NovoAutenticarUsuario calcula um hash ficticio: quando o usuario nao existe, a senha e
// comparada com ele, para o login demorar o mesmo e nao revelar quais nomes estao cadastrados.
func NovoAutenticarUsuario(repositorioUsuarios dominio.RepositorioUsuarios, servicoSenhas ServicoSenhas, emissorToken EmissorToken) (*AutenticarUsuario, error) {
	hashFicticio, erro := servicoSenhas.GerarHash(senhaDoHashFicticio)
	if erro != nil {
		return nil, fmt.Errorf("gerar hash ficticio: %w", erro)
	}
	return &AutenticarUsuario{
		repositorioUsuarios: repositorioUsuarios,
		servicoSenhas:       servicoSenhas,
		emissorToken:        emissorToken,
		hashFicticio:        hashFicticio,
	}, nil
}

func (autenticarUsuario *AutenticarUsuario) Executar(contexto context.Context, nomeUsuario string, senha string) (TokenAcesso, error) {
	usuario, erro := autenticarUsuario.repositorioUsuarios.BuscarPorNomeUsuario(contexto, nomeUsuario)
	if errors.Is(erro, dominio.ErroUsuarioNaoEncontrado) {
		return TokenAcesso{}, autenticarUsuario.recusarUsuarioInexistente(senha)
	}
	if erro != nil {
		return TokenAcesso{}, fmt.Errorf("buscar usuario: %w", erro)
	}

	senhaConfere, erro := autenticarUsuario.servicoSenhas.VerificarSenha(senha, usuario.HashSenha)
	if erro != nil {
		return TokenAcesso{}, fmt.Errorf("verificar senha: %w", erro)
	}
	if !senhaConfere {
		return TokenAcesso{}, dominio.ErroCredenciaisInvalidas
	}

	tokenAcesso, erro := autenticarUsuario.emissorToken.Emitir(usuario)
	if erro != nil {
		return TokenAcesso{}, fmt.Errorf("emitir token: %w", erro)
	}
	return tokenAcesso, nil
}

func (autenticarUsuario *AutenticarUsuario) recusarUsuarioInexistente(senha string) error {
	if _, erro := autenticarUsuario.servicoSenhas.VerificarSenha(senha, autenticarUsuario.hashFicticio); erro != nil {
		return fmt.Errorf("verificar senha no hash ficticio: %w", erro)
	}
	return dominio.ErroCredenciaisInvalidas
}
