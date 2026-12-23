// Package migracoes aplica as migracoes em SQL puro de um servico na inicializacao (ADR 0012).
// As migracoes sao numeradas, so andam para a frente e ficam registradas na tabela
// migracoes_aplicadas do schema do servico. Um advisory lock impede que varias replicas
// subindo juntas apliquem a mesma migracao.
package migracoes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/bancodedados"
)

// Migracao e um arquivo SQL numerado, como 0001_cria_tabela_usuarios.sql.
type Migracao struct {
	Versao      int
	Nome        string
	ConteudoSql string
}

var formatoNomeArquivo = regexp.MustCompile(`^(\d{4})_([a-z0-9_]+)\.sql$`)

const sqlCriarTabelaControle = `CREATE TABLE IF NOT EXISTS migracoes_aplicadas (
	versao integer PRIMARY KEY,
	nome text NOT NULL,
	aplicada_em timestamptz NOT NULL DEFAULT now()
)`

// LerMigracoes le os arquivos .sql da raiz do sistema de arquivos, em ordem de versao.
func LerMigracoes(arquivos fs.FS) ([]Migracao, error) {
	entradas, erro := fs.ReadDir(arquivos, ".")
	if erro != nil {
		return nil, fmt.Errorf("listar migracoes: %w", erro)
	}
	var migracoesLidas []Migracao
	for _, entrada := range entradas {
		if entrada.IsDir() || !strings.HasSuffix(entrada.Name(), ".sql") {
			continue
		}
		// Um .sql fora do padrao seria ignorado em silencio e nunca aplicado: melhor nao subir.
		if !formatoNomeArquivo.MatchString(entrada.Name()) {
			return nil, fmt.Errorf("migracao %s fora do padrao 0001_nome_em_minusculas.sql", entrada.Name())
		}
		migracao, erro := lerMigracao(arquivos, entrada.Name())
		if erro != nil {
			return nil, erro
		}
		migracoesLidas = append(migracoesLidas, migracao)
	}
	slices.SortFunc(migracoesLidas, func(primeira, segunda Migracao) int { return primeira.Versao - segunda.Versao })
	if erro := verificarVersoesUnicas(migracoesLidas); erro != nil {
		return nil, erro
	}
	return migracoesLidas, nil
}

func lerMigracao(arquivos fs.FS, nomeArquivo string) (Migracao, error) {
	partesNome := formatoNomeArquivo.FindStringSubmatch(nomeArquivo)
	versao, erro := strconv.Atoi(partesNome[1])
	if erro != nil {
		return Migracao{}, fmt.Errorf("versao da migracao %s: %w", nomeArquivo, erro)
	}
	conteudo, erro := fs.ReadFile(arquivos, nomeArquivo)
	if erro != nil {
		return Migracao{}, fmt.Errorf("ler migracao %s: %w", nomeArquivo, erro)
	}
	return Migracao{Versao: versao, Nome: partesNome[2], ConteudoSql: string(conteudo)}, nil
}

func verificarVersoesUnicas(migracoesOrdenadas []Migracao) error {
	for indice := 1; indice < len(migracoesOrdenadas); indice++ {
		if migracoesOrdenadas[indice].Versao == migracoesOrdenadas[indice-1].Versao {
			return fmt.Errorf("versao de migracao repetida: %d", migracoesOrdenadas[indice].Versao)
		}
	}
	return nil
}

// AplicarMigracoes aplica, em ordem, as migracoes ainda nao registradas, cada uma na sua
// propria transacao. nomeTrava identifica o servico no advisory lock.
func AplicarMigracoes(contexto context.Context, banco *sql.DB, nomeTrava string, migracoesOrdenadas []Migracao) (erroFinal error) {
	// O advisory lock pertence a sessao: toda a rotina usa a mesma conexao.
	conexao, erro := banco.Conn(contexto)
	if erro != nil {
		return fmt.Errorf("obter conexao para as migracoes: %w", erro)
	}
	defer fecharConexao(conexao, &erroFinal)

	if _, erro := conexao.ExecContext(contexto, "SELECT pg_advisory_lock(hashtext($1))", nomeTrava); erro != nil {
		return fmt.Errorf("obter a trava das migracoes: %w", erro)
	}
	defer liberarTrava(conexao, nomeTrava, &erroFinal)

	if _, erro := conexao.ExecContext(contexto, sqlCriarTabelaControle); erro != nil {
		return fmt.Errorf("criar a tabela de controle das migracoes: %w", erro)
	}
	versoesAplicadas, erro := lerVersoesAplicadas(contexto, conexao)
	if erro != nil {
		return erro
	}
	for _, migracao := range migracoesOrdenadas {
		if versoesAplicadas[migracao.Versao] {
			continue
		}
		if erro := aplicarMigracao(contexto, conexao, migracao); erro != nil {
			return erro
		}
	}
	return nil
}

func lerVersoesAplicadas(contexto context.Context, conexao *sql.Conn) (versoesAplicadas map[int]bool, erroFinal error) {
	linhas, erro := conexao.QueryContext(contexto, "SELECT versao FROM migracoes_aplicadas")
	if erro != nil {
		return nil, fmt.Errorf("consultar migracoes aplicadas: %w", erro)
	}
	defer func() {
		if erro := linhas.Close(); erro != nil {
			erroFinal = errors.Join(erroFinal, fmt.Errorf("fechar consulta das migracoes: %w", erro))
		}
	}()
	versoesAplicadas = map[int]bool{}
	for linhas.Next() {
		var versao int
		if erro := linhas.Scan(&versao); erro != nil {
			return nil, fmt.Errorf("ler versao aplicada: %w", erro)
		}
		versoesAplicadas[versao] = true
	}
	if erro := linhas.Err(); erro != nil {
		return nil, fmt.Errorf("percorrer migracoes aplicadas: %w", erro)
	}
	return versoesAplicadas, nil
}

func aplicarMigracao(contexto context.Context, conexao *sql.Conn, migracao Migracao) error {
	transacao, erro := conexao.BeginTx(contexto, nil)
	if erro != nil {
		return fmt.Errorf("iniciar transacao da migracao %04d: %w", migracao.Versao, erro)
	}
	if _, erro := transacao.ExecContext(contexto, migracao.ConteudoSql); erro != nil {
		return desfazerTransacao(transacao, fmt.Errorf("aplicar migracao %04d_%s: %w", migracao.Versao, migracao.Nome, erro))
	}
	if _, erro := transacao.ExecContext(contexto,
		"INSERT INTO migracoes_aplicadas (versao, nome) VALUES ($1, $2)", migracao.Versao, migracao.Nome); erro != nil {
		return desfazerTransacao(transacao, fmt.Errorf("registrar migracao %04d: %w", migracao.Versao, erro))
	}
	if erro := transacao.Commit(); erro != nil {
		return fmt.Errorf("confirmar migracao %04d: %w", migracao.Versao, erro)
	}
	return nil
}

func desfazerTransacao(transacao *sql.Tx, erroOriginal error) error {
	if erro := transacao.Rollback(); erro != nil {
		return errors.Join(erroOriginal, fmt.Errorf("desfazer transacao: %w", erro))
	}
	return erroOriginal
}

// liberarTrava usa um contexto proprio: mesmo com o contexto original cancelado, a trava
// precisa ser devolvida antes de a conexao voltar ao pool.
func liberarTrava(conexao *sql.Conn, nomeTrava string, erroFinal *error) {
	if _, erro := conexao.ExecContext(context.Background(), "SELECT pg_advisory_unlock(hashtext($1))", nomeTrava); erro != nil {
		*erroFinal = errors.Join(*erroFinal, fmt.Errorf("liberar a trava das migracoes: %w", erro))
	}
}

func fecharConexao(conexao *sql.Conn, erroFinal *error) {
	if erro := conexao.Close(); erro != nil {
		*erroFinal = errors.Join(*erroFinal, fmt.Errorf("devolver conexao das migracoes: %w", erro))
	}
}

// AbrirBancoMigrado abre a conexao do servico e so a devolve depois de aplicar as migracoes:
// nenhum servico atende com o schema desatualizado.
func AbrirBancoMigrado(contexto context.Context, configuracaoBanco bancodedados.Configuracao, nomeTrava string, arquivosMigracoes fs.FS) (*sql.DB, error) {
	banco, erro := bancodedados.Abrir(contexto, bancodedados.MontarUrlConexao(configuracaoBanco))
	if erro != nil {
		return nil, erro
	}
	migracoesLidas, erro := LerMigracoes(arquivosMigracoes)
	if erro != nil {
		return nil, errors.Join(fmt.Errorf("ler migracoes: %w", erro), banco.Close())
	}
	if erro := AplicarMigracoes(contexto, banco, nomeTrava, migracoesLidas); erro != nil {
		return nil, errors.Join(fmt.Errorf("aplicar migracoes: %w", erro), banco.Close())
	}
	return banco, nil
}
