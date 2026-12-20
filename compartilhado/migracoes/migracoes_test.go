package migracoes

import (
	"testing"
	"testing/fstest"
)

func TestLerMigracoes(t *testing.T) {
	t.Run("deve ler as migracoes em ordem de versao, com versao e nome tirados do arquivo", func(t *testing.T) {
		arquivos := fstest.MapFS{
			"0002_cria_indice.sql":          {Data: []byte("CREATE INDEX indice ON tabela (coluna);")},
			"0001_cria_tabela_usuarios.sql": {Data: []byte("CREATE TABLE usuarios (id uuid);")},
		}
		migracoesLidas, erro := LerMigracoes(arquivos)
		if erro != nil {
			t.Fatalf("ler migracoes: %v", erro)
		}
		if len(migracoesLidas) != 2 {
			t.Fatalf("esperava 2 migracoes, recebeu %d", len(migracoesLidas))
		}
		primeira := migracoesLidas[0]
		if primeira.Versao != 1 || primeira.Nome != "cria_tabela_usuarios" || primeira.ConteudoSql != "CREATE TABLE usuarios (id uuid);" {
			t.Fatalf("primeira migracao inesperada: %+v", primeira)
		}
		if migracoesLidas[1].Versao != 2 {
			t.Fatalf("segunda migracao fora de ordem: %+v", migracoesLidas[1])
		}
	})

	t.Run("deve ignorar arquivos que nao sao .sql", func(t *testing.T) {
		arquivos := fstest.MapFS{
			"0001_cria_tabela.sql": {Data: []byte("SELECT 1;")},
			"migracoes.go":         {Data: []byte("package migracoes")},
			"LEIAME.md":            {Data: []byte("# migracoes")},
		}
		migracoesLidas, erro := LerMigracoes(arquivos)
		if erro != nil {
			t.Fatalf("ler migracoes: %v", erro)
		}
		if len(migracoesLidas) != 1 {
			t.Fatalf("esperava 1 migracao, recebeu %d", len(migracoesLidas))
		}
	})

	t.Run("deve recusar arquivo .sql fora do padrao de nome em vez de ignora-lo", func(t *testing.T) {
		for _, nomeForaDoPadrao := range []string{"1_sem_quatro_digitos.sql", "0003_Com_Maiuscula.sql", "0004-com-hifen.sql"} {
			arquivos := fstest.MapFS{nomeForaDoPadrao: {Data: []byte("SELECT 1;")}}
			if _, erro := LerMigracoes(arquivos); erro == nil {
				t.Fatalf("esperava erro para %s", nomeForaDoPadrao)
			}
		}
	})

	t.Run("deve recusar duas migracoes com a mesma versao", func(t *testing.T) {
		arquivos := fstest.MapFS{
			"0001_cria_tabela.sql": {Data: []byte("SELECT 1;")},
			"0001_cria_indice.sql": {Data: []byte("SELECT 1;")},
		}
		if _, erro := LerMigracoes(arquivos); erro == nil {
			t.Fatal("esperava erro de versao repetida")
		}
	})
}
