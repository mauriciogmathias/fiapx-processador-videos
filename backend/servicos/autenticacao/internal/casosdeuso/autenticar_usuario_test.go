package casosdeuso

import (
	"context"
	"errors"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

type cenarioLogin struct {
	repositorio       *repositorioEmMemoria
	servicoSenhas     *servicoSenhasFalso
	emissorToken      *emissorTokenFalso
	autenticarUsuario *AutenticarUsuario
}

func montarCenarioLoginComMaria(t *testing.T) cenarioLogin {
	t.Helper()
	repositorio := novoRepositorioEmMemoria()
	servicoSenhas := &servicoSenhasFalso{}
	if _, erro := NovoCadastrarUsuario(repositorio, servicoSenhas, &emissorTokenFalso{}, relogioFixo).Executar(context.Background(), pedidoCadastroValido()); erro != nil {
		t.Fatalf("cadastrar maria: %v", erro)
	}
	emissorToken := &emissorTokenFalso{}
	autenticarUsuario, erro := NovoAutenticarUsuario(repositorio, servicoSenhas, emissorToken)
	if erro != nil {
		t.Fatalf("montar caso de uso: %v", erro)
	}
	return cenarioLogin{repositorio: repositorio, servicoSenhas: servicoSenhas, emissorToken: emissorToken, autenticarUsuario: autenticarUsuario}
}

func TestAutenticarUsuario(t *testing.T) {
	t.Run("deve emitir o token para o usuario com nome e senha corretos", func(t *testing.T) {
		cenario := montarCenarioLoginComMaria(t)
		tokenAcesso, erro := cenario.autenticarUsuario.Executar(context.Background(), "maria.silva", "uma frase longa")
		if erro != nil {
			t.Fatalf("login: %v", erro)
		}
		if tokenAcesso.Token != "token-de-maria.silva" {
			t.Fatalf("token inesperado: %s", tokenAcesso.Token)
		}
		if len(cenario.emissorToken.usuariosEmitidos) != 1 || cenario.emissorToken.usuariosEmitidos[0].Email != "maria@exemplo.com" {
			t.Fatalf("o token deveria levar o usuario cadastrado: %+v", cenario.emissorToken.usuariosEmitidos)
		}
	})

	t.Run("deve recusar senha errada sem emitir token", func(t *testing.T) {
		cenario := montarCenarioLoginComMaria(t)
		_, erro := cenario.autenticarUsuario.Executar(context.Background(), "maria.silva", "senha errada")
		if !errors.Is(erro, dominio.ErroCredenciaisInvalidas) {
			t.Fatalf("esperava ErroCredenciaisInvalidas, recebeu %v", erro)
		}
		if len(cenario.emissorToken.usuariosEmitidos) != 0 {
			t.Fatal("nao deveria emitir token")
		}
	})

	t.Run("deve recusar usuario inexistente com o mesmo erro da senha errada", func(t *testing.T) {
		cenario := montarCenarioLoginComMaria(t)
		_, erro := cenario.autenticarUsuario.Executar(context.Background(), "ninguem", "uma frase longa")
		if !errors.Is(erro, dominio.ErroCredenciaisInvalidas) {
			t.Fatalf("esperava ErroCredenciaisInvalidas, recebeu %v", erro)
		}
	})

	t.Run("deve conferir a senha no hash ficticio quando o usuario nao existe, para igualar o tempo", func(t *testing.T) {
		cenario := montarCenarioLoginComMaria(t)
		if _, erro := cenario.autenticarUsuario.Executar(context.Background(), "ninguem", "qualquer senha"); !errors.Is(erro, dominio.ErroCredenciaisInvalidas) {
			t.Fatalf("esperava ErroCredenciaisInvalidas, recebeu %v", erro)
		}
		hashesConferidos := cenario.servicoSenhas.hashesConferidos
		if len(hashesConferidos) != 1 || hashesConferidos[0] != prefixoHashFalso+senhaDoHashFicticio {
			t.Fatalf("esperava uma verificacao no hash ficticio, recebeu %v", hashesConferidos)
		}
	})

	t.Run("deve repassar a falha do banco sem tratar como credencial invalida", func(t *testing.T) {
		cenario := montarCenarioLoginComMaria(t)
		cenario.repositorio.erroForcado = erroBancoIndisponivel
		_, erro := cenario.autenticarUsuario.Executar(context.Background(), "maria.silva", "uma frase longa")
		if !errors.Is(erro, erroBancoIndisponivel) || errors.Is(erro, dominio.ErroCredenciaisInvalidas) {
			t.Fatalf("esperava a falha do banco, recebeu %v", erro)
		}
	})
}
