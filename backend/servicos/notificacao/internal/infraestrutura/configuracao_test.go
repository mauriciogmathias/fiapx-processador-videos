package infraestrutura

import (
	"strings"
	"testing"
)

func definirVariaveisValidas(t *testing.T) {
	t.Helper()
	variaveis := map[string]string{
		"ENDERECO_BANCO": "postgres:5432", "NOME_BANCO": "fiapx", "USUARIO_BANCO": "usuario_notificacao", "SENHA_BANCO": "senha-de-teste",
		"ENDERECO_RABBITMQ": "rabbitmq:5672", "USUARIO_RABBITMQ": "fiapx", "SENHA_RABBITMQ": "senha-de-teste",
		"ENDERECO_SMTP": "mailpit:1025", "ENDERECO_SMTP_SEM_TLS": "", "USUARIO_SMTP": "", "SENHA_SMTP": "", "REMETENTE_EMAIL": "", "PORTA_HTTP": "",
		"ENDERECO_PUBLICO": "http://localhost:8080/",
	}
	for nome, valor := range variaveis {
		t.Setenv(nome, valor)
	}
}

func TestLerConfiguracao(t *testing.T) {
	t.Run("deve usar os padroes e nenhuma autenticacao no SMTP, como no Mailpit", func(t *testing.T) {
		definirVariaveisValidas(t)
		configuracaoLida, erro := LerConfiguracao()
		if erro != nil {
			t.Fatal(erro)
		}
		if configuracaoLida.PortaHttp != "8080" || configuracaoLida.Smtp.Remetente.Address != "nao-responda@fiapx.example" ||
			configuracaoLida.Smtp.Endereco != "mailpit:1025" || configuracaoLida.Smtp.Usuario != "" || configuracaoLida.EnderecoPublico != "http://localhost:8080" {
			t.Fatal("padroes inesperados")
		}
	})

	t.Run("deve aceitar um servidor SMTP com autenticacao e outro remetente", func(t *testing.T) {
		definirVariaveisValidas(t)
		t.Setenv("USUARIO_SMTP", "conta")
		t.Setenv("SENHA_SMTP", "senha-smtp")
		t.Setenv("REMETENTE_EMAIL", "Avisos <avisos@exemplo.com>")
		configuracaoLida, erro := LerConfiguracao()
		if erro != nil {
			t.Fatal(erro)
		}
		if configuracaoLida.Smtp.Usuario != "conta" || configuracaoLida.Smtp.Senha != "senha-smtp" || configuracaoLida.Smtp.Remetente.Address != "avisos@exemplo.com" {
			t.Fatal("valores lidos diferentes dos definidos")
		}
	})

	t.Run("deve exigir TLS de qualquer servidor SMTP, a nao ser do endereco liberado", func(t *testing.T) {
		definirVariaveisValidas(t)
		configuracaoLida, erro := LerConfiguracao()
		if erro != nil || configuracaoLida.Smtp.EnderecoSemTls != "" {
			t.Fatalf("sem a variavel nenhum endereco pode ser liberado: %q, %v", configuracaoLida.Smtp.EnderecoSemTls, erro)
		}
		t.Setenv("ENDERECO_SMTP_SEM_TLS", "mailpit:1025")
		configuracaoLida, erro = LerConfiguracao()
		if erro != nil || configuracaoLida.Smtp.EnderecoSemTls != "mailpit:1025" {
			t.Fatalf("endereco liberado=%q erro=%v", configuracaoLida.Smtp.EnderecoSemTls, erro)
		}
	})

	t.Run("deve listar juntas todas as variaveis com problema", func(t *testing.T) {
		definirVariaveisValidas(t)
		t.Setenv("ENDERECO_SMTP", "")
		t.Setenv("ENDERECO_PUBLICO", "")
		t.Setenv("USUARIO_SMTP", "conta")
		t.Setenv("REMETENTE_EMAIL", "sem arroba")
		_, erro := LerConfiguracao()
		if erro == nil {
			t.Fatal("esperava erro")
		}
		for _, nome := range []string{"ENDERECO_SMTP", "ENDERECO_PUBLICO", "SENHA_SMTP", "REMETENTE_EMAIL"} {
			if !strings.Contains(erro.Error(), nome) {
				t.Errorf("o erro devia citar %s: %v", nome, erro)
			}
		}
	})
}
