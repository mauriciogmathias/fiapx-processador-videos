package apihttp

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

const caminhoRecuperacaoSenha = "/api/autenticacao/recuperacao-senha"
const caminhoSenhaNova = "/api/autenticacao/nova-senha"
const respostaErroInterno = `{"codigo":"ERRO_INTERNO","mensagem":"Ocorreu um erro inesperado. Tente novamente em instantes."}`

func TestRotaRecuperacaoSenha(t *testing.T) {
	t.Run("deve responder 202 sem corpo", func(t *testing.T) {
		cenario := montarCenarioApi(nil)
		verificarResposta(t, enviar(cenario.rotas, http.MethodPost, caminhoRecuperacaoSenha, `{"email":"maria@exemplo.com"}`), http.StatusAccepted, "")
		if cenario.solicitador.emailRecebido != "maria@exemplo.com" {
			t.Fatalf("e-mail inesperado: %s", cenario.solicitador.emailRecebido)
		}
	})

	t.Run("deve recusar corpo com campo fora do contrato", func(t *testing.T) {
		verificarResposta(t, enviar(montarCenarioApi(nil).rotas, http.MethodPost, caminhoRecuperacaoSenha, `{"nomeUsuario":"maria"}`), http.StatusBadRequest, respostaCorpoInvalido)
	})

	casos := []struct {
		descricao      string
		erro           error
		statusEsperado int
		corpoEsperado  string
	}{
		{"deve responder 400 para e-mail invalido", dominio.ErroEmailInvalido, http.StatusBadRequest, `{"codigo":"EMAIL_INVALIDO","mensagem":"Informe um e-mail válido."}`},
		{"deve responder 503 quando a fila esta fora do ar, sem a causa", fmt.Errorf("%w: conexao recusada", casosdeuso.ErroEnvioLinkIndisponivel), http.StatusServiceUnavailable,
			`{"codigo":"ENVIO_INDISPONIVEL","mensagem":"Não foi possível enviar o e-mail agora. Tente de novo em instantes."}`},
		{"deve responder 500 generico quando o banco falha", errors.New("conexao recusada pelo banco"), http.StatusInternalServerError, respostaErroInterno},
	}
	for _, caso := range casos {
		t.Run(caso.descricao, func(t *testing.T) {
			cenario := montarCenarioApi(nil)
			cenario.solicitador.erroDevolvido = caso.erro
			verificarResposta(t, enviar(cenario.rotas, http.MethodPost, caminhoRecuperacaoSenha, `{"email":"maria@exemplo.com"}`), caso.statusEsperado, caso.corpoEsperado)
		})
	}
}

func TestRotaSenhaNova(t *testing.T) {
	const corpoValido = `{"codigo":"CODIGO","senha":"outra frase longa"}`

	t.Run("deve responder 204 depois de trocar a senha", func(t *testing.T) {
		cenario := montarCenarioApi(nil)
		verificarResposta(t, enviar(cenario.rotas, http.MethodPost, caminhoSenhaNova, corpoValido), http.StatusNoContent, "")
		if cenario.redefinidor.codigoRecebido != "CODIGO" || cenario.redefinidor.senhaRecebida != "outra frase longa" {
			t.Fatalf("pedido inesperado: %+v", cenario.redefinidor)
		}
	})

	t.Run("deve recusar corpo null", func(t *testing.T) {
		verificarResposta(t, enviar(montarCenarioApi(nil).rotas, http.MethodPost, caminhoSenhaNova, "null"), http.StatusBadRequest, respostaCorpoInvalido)
	})

	casos := []struct {
		descricao      string
		erro           error
		statusEsperado int
		corpoEsperado  string
	}{
		{"deve responder 400 para link vencido, usado ou inexistente", dominio.ErroLinkSenhaInvalido, http.StatusBadRequest, `{"codigo":"LINK_SENHA_INVALIDO","mensagem":"O link é inválido, venceu ou já foi usado. Peça outro."}`},
		{"deve responder 400 para senha invalida", dominio.ErroSenhaInvalida, http.StatusBadRequest, `{"codigo":"SENHA_INVALIDA","mensagem":"A senha deve ter de 8 a 128 caracteres."}`},
		{"deve responder 500 generico quando o banco falha", errors.New("conexao recusada pelo banco"), http.StatusInternalServerError, respostaErroInterno},
	}
	for _, caso := range casos {
		t.Run(caso.descricao, func(t *testing.T) {
			cenario := montarCenarioApi(nil)
			cenario.redefinidor.erroDevolvido = caso.erro
			verificarResposta(t, enviar(cenario.rotas, http.MethodPost, caminhoSenhaNova, corpoValido), caso.statusEsperado, caso.corpoEsperado)
		})
	}
}
