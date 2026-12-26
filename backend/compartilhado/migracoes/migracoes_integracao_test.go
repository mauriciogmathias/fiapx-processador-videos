package migracoes

import (
	"context"
	"database/sql"
	"sync"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/bancodedados/bancodetestes"
)

const (
	nomeTravaTeste               = "migracoes-teste"
	quantidadeSessoesVerificacao = 2
)

// verificarTravaLivre pega e devolve a trava na conexao recebida.
func verificarTravaLivre(t *testing.T, conexao *sql.Conn) {
	t.Helper()
	var travaLivre bool
	if erro := conexao.QueryRowContext(context.Background(), "SELECT pg_try_advisory_lock(hashtext($1))", nomeTravaTeste).Scan(&travaLivre); erro != nil {
		t.Fatalf("testar trava: %v", erro)
	}
	if !travaLivre {
		t.Fatal("a trava continuou presa em outra sessao")
	}
	if _, erro := conexao.ExecContext(context.Background(), "SELECT pg_advisory_unlock(hashtext($1))", nomeTravaTeste); erro != nil {
		t.Fatalf("devolver trava: %v", erro)
	}
}

func contarLinhas(t *testing.T, banco *sql.DB, consulta string) int {
	t.Helper()
	var quantidade int
	if erro := banco.QueryRowContext(context.Background(), consulta).Scan(&quantidade); erro != nil {
		t.Fatalf("contar linhas (%s): %v", consulta, erro)
	}
	return quantidade
}

func TestAplicarMigracoesNoBanco(t *testing.T) {
	migracoesTeste := []Migracao{
		{Versao: 1, Nome: "cria_tabela", ConteudoSql: "CREATE TABLE exemplos (id integer PRIMARY KEY); CREATE INDEX exemplos_id ON exemplos (id);"},
		{Versao: 2, Nome: "insere_linha", ConteudoSql: "INSERT INTO exemplos (id) VALUES (1);"},
	}

	t.Run("deve aplicar as migracoes em ordem e registrar cada uma", func(t *testing.T) {
		banco := bancodetestes.AbrirEmSchemaTemporario(t)
		if erro := AplicarMigracoes(context.Background(), banco, nomeTravaTeste, migracoesTeste); erro != nil {
			t.Fatalf("aplicar: %v", erro)
		}
		if quantidade := contarLinhas(t, banco, "SELECT count(*) FROM exemplos"); quantidade != 1 {
			t.Fatalf("esperava 1 linha em exemplos, recebeu %d", quantidade)
		}
		if quantidade := contarLinhas(t, banco, "SELECT count(*) FROM migracoes_aplicadas WHERE versao IN (1, 2)"); quantidade != 2 {
			t.Fatalf("esperava 2 migracoes registradas, recebeu %d", quantidade)
		}
	})

	t.Run("nao deve reaplicar migracoes ja registradas", func(t *testing.T) {
		banco := bancodetestes.AbrirEmSchemaTemporario(t)
		for tentativa := 1; tentativa <= 2; tentativa++ {
			if erro := AplicarMigracoes(context.Background(), banco, nomeTravaTeste, migracoesTeste); erro != nil {
				t.Fatalf("aplicar na tentativa %d: %v", tentativa, erro)
			}
		}
		if quantidade := contarLinhas(t, banco, "SELECT count(*) FROM exemplos"); quantidade != 1 {
			t.Fatalf("a migracao 2 foi reaplicada: %d linhas", quantidade)
		}
	})

	t.Run("deve aplicar uma vez so quando varias replicas sobem ao mesmo tempo", func(t *testing.T) {
		banco := bancodetestes.AbrirEmSchemaTemporario(t)
		// A espera mantem a primeira replica dentro da migracao enquanto as outras tentam.
		migracaoDemorada := []Migracao{{Versao: 1, Nome: "cria_tabela_devagar", ConteudoSql: "SELECT pg_sleep(0.3); CREATE TABLE exemplos (id integer);"}}
		const quantidadeReplicas = 4
		errosReplicas := make([]error, quantidadeReplicas)
		var grupoReplicas sync.WaitGroup
		for indiceReplica := range quantidadeReplicas {
			grupoReplicas.Go(func() {
				errosReplicas[indiceReplica] = AplicarMigracoes(context.Background(), banco, nomeTravaTeste, migracaoDemorada)
			})
		}
		grupoReplicas.Wait()
		for indiceReplica, erro := range errosReplicas {
			if erro != nil {
				t.Fatalf("replica %d falhou: %v", indiceReplica, erro)
			}
		}
		if quantidade := contarLinhas(t, banco, "SELECT count(*) FROM migracoes_aplicadas"); quantidade != 1 {
			t.Fatalf("esperava 1 registro, recebeu %d", quantidade)
		}
	})

	t.Run("deve desfazer a migracao com erro sem registra-la", func(t *testing.T) {
		banco := bancodetestes.AbrirEmSchemaTemporario(t)
		migracoesComErro := []Migracao{{Versao: 1, Nome: "falha_no_meio", ConteudoSql: "CREATE TABLE exemplos (id integer); SELECT * FROM tabela_inexistente;"}}
		if erro := AplicarMigracoes(context.Background(), banco, nomeTravaTeste, migracoesComErro); erro == nil {
			t.Fatal("esperava erro na migracao")
		}
		if quantidade := contarLinhas(t, banco, "SELECT count(*) FROM migracoes_aplicadas"); quantidade != 0 {
			t.Fatalf("a migracao com erro foi registrada: %d", quantidade)
		}
		if quantidade := contarLinhas(t, banco, "SELECT count(*) FROM pg_tables WHERE tablename = 'exemplos' AND schemaname = current_schema()"); quantidade != 0 {
			t.Fatal("a tabela da migracao com erro ficou criada")
		}
	})

	t.Run("deve liberar a trava depois de aplicar", func(t *testing.T) {
		banco := bancodetestes.AbrirEmSchemaTemporario(t)
		if erro := AplicarMigracoes(context.Background(), banco, nomeTravaTeste, migracoesTeste); erro != nil {
			t.Fatalf("aplicar: %v", erro)
		}
		// A trava e reentrante na mesma sessao: testada so na conexao que aplicou, ela pareceria
		// livre mesmo presa. Com duas conexoes abertas ao mesmo tempo, ao menos uma e outra sessao.
		for indiceConexao := range quantidadeSessoesVerificacao {
			conexao, erro := banco.Conn(context.Background())
			if erro != nil {
				t.Fatalf("abrir conexao %d: %v", indiceConexao, erro)
			}
			t.Cleanup(func() {
				if erro := conexao.Close(); erro != nil {
					t.Errorf("fechar conexao %d: %v", indiceConexao, erro)
				}
			})
			verificarTravaLivre(t, conexao)
		}
	})
}
