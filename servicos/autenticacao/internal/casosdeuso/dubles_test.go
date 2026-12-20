package casosdeuso

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/autenticacao/internal/dominio"
)

var momentoFixo = time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)

func relogioFixo() time.Time { return momentoFixo }

var erroBancoIndisponivel = errors.New("banco indisponivel")

// repositorioEmMemoria imita as restricoes de unicidade da tabela usuarios.
type repositorioEmMemoria struct {
	usuariosPorNome map[string]dominio.Usuario
	erroForcado     error
}

func novoRepositorioEmMemoria() *repositorioEmMemoria {
	return &repositorioEmMemoria{usuariosPorNome: map[string]dominio.Usuario{}}
}

func (repositorio *repositorioEmMemoria) Inserir(contexto context.Context, usuario dominio.Usuario) error {
	if repositorio.erroForcado != nil {
		return repositorio.erroForcado
	}
	if _, existe := repositorio.usuariosPorNome[usuario.NomeUsuario]; existe {
		return dominio.ErroNomeUsuarioEmUso
	}
	for _, usuarioExistente := range repositorio.usuariosPorNome {
		if strings.EqualFold(usuarioExistente.Email, usuario.Email) {
			return dominio.ErroEmailEmUso
		}
	}
	repositorio.usuariosPorNome[usuario.NomeUsuario] = usuario
	return nil
}

func (repositorio *repositorioEmMemoria) BuscarPorNomeUsuario(contexto context.Context, nomeUsuario string) (dominio.Usuario, error) {
	if repositorio.erroForcado != nil {
		return dominio.Usuario{}, repositorio.erroForcado
	}
	usuario, existe := repositorio.usuariosPorNome[nomeUsuario]
	if !existe {
		return dominio.Usuario{}, dominio.ErroUsuarioNaoEncontrado
	}
	return usuario, nil
}

// servicoSenhasFalso usa um "hash" legivel e anota cada hash conferido.
type servicoSenhasFalso struct {
	hashesConferidos []string
}

const prefixoHashFalso = "hash-falso:"

func (servicoSenhas *servicoSenhasFalso) GerarHash(senha string) (string, error) {
	return prefixoHashFalso + senha, nil
}

func (servicoSenhas *servicoSenhasFalso) VerificarSenha(senha string, hashSenha string) (bool, error) {
	servicoSenhas.hashesConferidos = append(servicoSenhas.hashesConferidos, hashSenha)
	return hashSenha == prefixoHashFalso+senha, nil
}

type emissorTokenFalso struct {
	usuariosEmitidos []dominio.Usuario
}

func (emissorToken *emissorTokenFalso) Emitir(usuario dominio.Usuario) (TokenAcesso, error) {
	emissorToken.usuariosEmitidos = append(emissorToken.usuariosEmitidos, usuario)
	return TokenAcesso{Token: "token-de-" + usuario.NomeUsuario, ExpiraEm: momentoFixo.Add(time.Hour)}, nil
}
