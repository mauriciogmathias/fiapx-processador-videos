package casosdeuso

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

// RedefinirSenha atende RL20: troca a senha de quem chegou pelo link do e-mail.
type RedefinirSenha struct {
	repositorioRecuperacoes dominio.RepositorioRecuperacoesSenha
	servicoSenhas           ServicoSenhas
	obterAgora              func() time.Time
}

func NovoRedefinirSenha(repositorioRecuperacoes dominio.RepositorioRecuperacoesSenha, servicoSenhas ServicoSenhas, obterAgora func() time.Time) *RedefinirSenha {
	return &RedefinirSenha{repositorioRecuperacoes: repositorioRecuperacoes, servicoSenhas: servicoSenhas, obterAgora: obterAgora}
}

// Executar valida a senha antes de usar o codigo: uma senha curta demais nao gasta o link.
func (redefinirSenha *RedefinirSenha) Executar(contexto context.Context, codigo string, novaSenha string) error {
	if erro := dominio.ValidarSenha(novaSenha); erro != nil {
		return erro
	}
	novoHashSenha, erro := redefinirSenha.servicoSenhas.GerarHash(novaSenha)
	if erro != nil {
		return fmt.Errorf("gerar hash da senha: %w", erro)
	}
	erro = redefinirSenha.repositorioRecuperacoes.RedefinirSenha(contexto, dominio.CalcularHashCodigo(codigo), novoHashSenha, redefinirSenha.obterAgora().UTC())
	if erro != nil && !errors.Is(erro, dominio.ErroLinkSenhaInvalido) {
		return fmt.Errorf("redefinir a senha: %w", erro)
	}
	return erro
}
