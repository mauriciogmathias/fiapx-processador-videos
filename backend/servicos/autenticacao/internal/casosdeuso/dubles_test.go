package casosdeuso

import (
	"context"
	"errors"
	"strings"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

var momentoFixo = time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)

func relogioFixo() time.Time { return momentoFixo }

var erroBancoIndisponivel = errors.New("banco indisponivel")

// repositorioEmMemoria imita as restricoes de unicidade da tabela usuarios e o pedido unico, por
// usuario, da tabela recuperacoes_senha.
type repositorioEmMemoria struct {
	usuariosPorNome map[string]dominio.Usuario
	recuperacoes    map[uuid.UUID]dominio.RecuperacaoSenha
	erroForcado     error
}

func novoRepositorioEmMemoria() *repositorioEmMemoria {
	return &repositorioEmMemoria{usuariosPorNome: map[string]dominio.Usuario{}, recuperacoes: map[uuid.UUID]dominio.RecuperacaoSenha{}}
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

func (repositorio *repositorioEmMemoria) BuscarPorEmail(contexto context.Context, email string) (dominio.Usuario, error) {
	if repositorio.erroForcado != nil {
		return dominio.Usuario{}, repositorio.erroForcado
	}
	for _, usuario := range repositorio.usuariosPorNome {
		if strings.EqualFold(usuario.Email, email) {
			return usuario, nil
		}
	}
	return dominio.Usuario{}, dominio.ErroUsuarioNaoEncontrado
}

func (repositorio *repositorioEmMemoria) Salvar(contexto context.Context, recuperacao dominio.RecuperacaoSenha) error {
	repositorio.recuperacoes[recuperacao.IdentificadorUsuario] = recuperacao
	return repositorio.erroForcado
}

func (repositorio *repositorioEmMemoria) RedefinirSenha(contexto context.Context, hashCodigo string, novoHashSenha string, agora time.Time) error {
	if repositorio.erroForcado != nil {
		return repositorio.erroForcado
	}
	for nomeUsuario, usuario := range repositorio.usuariosPorNome {
		recuperacao, existe := repositorio.recuperacoes[usuario.Identificador]
		if existe && recuperacao.HashCodigo == hashCodigo && recuperacao.ExpiraEm.After(agora) {
			usuario.HashSenha = novoHashSenha
			repositorio.usuariosPorNome[nomeUsuario] = usuario
			delete(repositorio.recuperacoes, usuario.Identificador)
			return nil
		}
	}
	return dominio.ErroLinkSenhaInvalido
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
