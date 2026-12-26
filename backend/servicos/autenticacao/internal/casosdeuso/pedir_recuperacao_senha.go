package casosdeuso

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

// PedirRecuperacaoSenha atende RL20: manda por e-mail um link para criar uma senha nova.
type PedirRecuperacaoSenha struct {
	repositorioUsuarios     dominio.RepositorioUsuarios
	repositorioRecuperacoes dominio.RepositorioRecuperacoesSenha
	publicador              PublicadorLinkSenha
	validadeLink            time.Duration
	obterAgora              func() time.Time
}

func NovoPedirRecuperacaoSenha(repositorioUsuarios dominio.RepositorioUsuarios, repositorioRecuperacoes dominio.RepositorioRecuperacoesSenha, publicador PublicadorLinkSenha, validadeLink time.Duration, obterAgora func() time.Time) *PedirRecuperacaoSenha {
	return &PedirRecuperacaoSenha{
		repositorioUsuarios:     repositorioUsuarios,
		repositorioRecuperacoes: repositorioRecuperacoes,
		publicador:              publicador,
		validadeLink:            validadeLink,
		obterAgora:              obterAgora,
	}
}

// Executar devolve nil tambem quando nao ha conta com o e-mail, para a resposta nao revelar isso.
func (pedirRecuperacao *PedirRecuperacaoSenha) Executar(contexto context.Context, email string) error {
	if erro := dominio.ValidarEmail(email); erro != nil {
		return erro
	}
	usuario, erro := pedirRecuperacao.repositorioUsuarios.BuscarPorEmail(contexto, email)
	if errors.Is(erro, dominio.ErroUsuarioNaoEncontrado) {
		return nil
	}
	if erro != nil {
		return fmt.Errorf("buscar usuario: %w", erro)
	}
	recuperacao, codigo := dominio.NovaRecuperacaoSenha(usuario.Identificador, pedirRecuperacao.validadeLink, pedirRecuperacao.obterAgora().UTC())
	if erro := pedirRecuperacao.repositorioRecuperacoes.Salvar(contexto, recuperacao); erro != nil {
		return fmt.Errorf("salvar a recuperacao de senha: %w", erro)
	}
	if erro := pedirRecuperacao.publicador.PublicarLink(contexto, usuario, codigo, recuperacao.ExpiraEm); erro != nil {
		return fmt.Errorf("%w: %w", ErroEnvioLinkIndisponivel, erro)
	}
	return nil
}
