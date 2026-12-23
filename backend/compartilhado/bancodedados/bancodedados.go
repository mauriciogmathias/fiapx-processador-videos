// Package bancodedados abre o pool de conexoes com o PostgreSQL. E o unico pacote que importa o
// driver pgx (ADR 0012, dependencia aprovada); o resto do codigo usa so database/sql.
package bancodedados

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"time"

	// Registra o driver "pgx" no database/sql.
	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	nomeDriver = "pgx"
	// Limita as conexoes de cada replica, para a escala horizontal nao esgotar o PostgreSQL.
	maximoConexoesAbertas      = 10
	tempoMaximoVidaConexao     = 30 * time.Minute
	tempoMaximoPrimeiraConexao = 10 * time.Second
)

type Configuracao struct {
	Endereco  string
	NomeBanco string
	Usuario   string
	Senha     string
}

// MontarUrlConexao escapa usuario e senha, que podem ter qualquer caractere. Sem TLS: o banco
// so e alcancado pela rede interna do ambiente local (ADR 0016, limitacoes aceitas).
func MontarUrlConexao(configuracao Configuracao) string {
	urlConexao := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(configuracao.Usuario, configuracao.Senha),
		Host:     configuracao.Endereco,
		Path:     configuracao.NomeBanco,
		RawQuery: "sslmode=disable",
	}
	return urlConexao.String()
}

// Abrir cria o pool e confirma que o banco responde, para o servico nao subir sem banco.
func Abrir(contexto context.Context, urlConexao string) (*sql.DB, error) {
	banco, erro := sql.Open(nomeDriver, urlConexao)
	if erro != nil {
		return nil, fmt.Errorf("abrir pool do banco: %w", erro)
	}
	banco.SetMaxOpenConns(maximoConexoesAbertas)
	banco.SetConnMaxLifetime(tempoMaximoVidaConexao)

	contextoPrimeiraConexao, cancelar := context.WithTimeout(contexto, tempoMaximoPrimeiraConexao)
	defer cancelar()
	if erro := banco.PingContext(contextoPrimeiraConexao); erro != nil {
		return nil, fmt.Errorf("conectar ao banco: %w", fecharAposFalha(banco, erro))
	}
	return banco, nil
}

func fecharAposFalha(banco *sql.DB, erroOriginal error) error {
	if erro := banco.Close(); erro != nil {
		return fmt.Errorf("%w (e ao fechar o pool: %v)", erroOriginal, erro)
	}
	return erroOriginal
}
