package pontaaponta

import (
	"encoding/json/v2"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	variavelUrlMailpit         = "URL_MAILPIT_TESTES"
	caminhoRecuperacao         = "/api/autenticacao/recuperacao-senha"
	caminhoSenhaNova           = "/api/autenticacao/nova-senha"
	outraSenhaTeste            = "outra frase longa e facil de lembrar"
	tempoMaximoEsperaEmail     = 30 * time.Second
	intervaloVerificacaoEmails = 200 * time.Millisecond
)

var linkSenhaNova = regexp.MustCompile(`https?://\S+/#/nova-senha/(\S+)`)

// caixaEntrada le no Mailpit os e-mails recebidos por um endereco.
type caixaEntrada struct {
	ambiente ambientePontaAPonta
	email    string
}

func prepararCaixaEntrada(t *testing.T, email string) caixaEntrada {
	t.Helper()
	ambiente := prepararAmbiente(t)
	ambiente.urlServico = os.Getenv(variavelUrlMailpit)
	if ambiente.urlServico == "" {
		t.Skipf("defina %s para rodar os testes ponta a ponta com e-mail", variavelUrlMailpit)
	}
	return caixaEntrada{ambiente: ambiente, email: email}
}

func (caixa caixaEntrada) consultar(t *testing.T, caminho string, destino any) {
	t.Helper()
	resposta := caixa.ambiente.enviar(t, http.MethodGet, caminho, "")
	if resposta.codigoStatus != http.StatusOK {
		t.Fatalf("consultar o Mailpit: %d %s", resposta.codigoStatus, resposta.corpo)
	}
	if erro := json.Unmarshal([]byte(resposta.corpo), destino); erro != nil {
		t.Fatalf("ler a resposta do Mailpit: %v", erro)
	}
}

// listarIdentificadores devolve os e-mails do mais novo para o mais antigo.
func (caixa caixaEntrada) listarIdentificadores(t *testing.T) []string {
	t.Helper()
	var resultado struct {
		Emails []struct {
			Identificador string `json:"ID"`
		} `json:"messages"`
	}
	caixa.consultar(t, "/api/v1/search?query="+url.QueryEscape("to:"+caixa.email), &resultado)
	var identificadores []string
	for _, email := range resultado.Emails {
		identificadores = append(identificadores, email.Identificador)
	}
	return identificadores
}

// aguardarCodigo espera a caixa ter a quantidade de e-mails e le o codigo do link do mais novo.
func (caixa caixaEntrada) aguardarCodigo(t *testing.T, quantidadeEsperada int) string {
	t.Helper()
	limite := time.Now().Add(tempoMaximoEsperaEmail)
	identificadores := caixa.listarIdentificadores(t)
	for len(identificadores) < quantidadeEsperada {
		if time.Now().After(limite) {
			t.Fatalf("esperava %d e-mails, chegaram %d", quantidadeEsperada, len(identificadores))
		}
		time.Sleep(intervaloVerificacaoEmails)
		identificadores = caixa.listarIdentificadores(t)
	}
	var email struct {
		Texto string `json:"Text"`
	}
	caixa.consultar(t, "/api/v1/message/"+url.PathEscape(identificadores[0]), &email)
	partesLink := linkSenhaNova.FindStringSubmatch(email.Texto)
	if partesLink == nil {
		t.Fatalf("o e-mail nao tem o link de senha nova:\n%s", email.Texto)
	}
	return partesLink[1]
}

func corpoSenhaNova(codigo string, senha string) string {
	return `{"codigo":"` + codigo + `","senha":"` + senha + `"}`
}

func TestRecuperacaoSenhaPontaAPonta(t *testing.T) {
	ambiente := prepararAmbiente(t)
	nomeUsuario := gerarNomeUsuarioUnico(t)
	email := nomeUsuario + "@exemplo.com"
	caixa := prepararCaixaEntrada(t, email)
	if resposta := ambiente.enviar(t, http.MethodPost, "/api/autenticacao/cadastro", corpoCadastro(nomeUsuario, email)); resposta.codigoStatus != http.StatusCreated {
		t.Fatalf("cadastrar: %d %s", resposta.codigoStatus, resposta.corpo)
	}
	pedirLink := func(t *testing.T, email string) respostaHttp {
		t.Helper()
		resposta := ambiente.enviar(t, http.MethodPost, caminhoRecuperacao, `{"email":"`+email+`"}`)
		if resposta.codigoStatus != http.StatusAccepted {
			t.Fatalf("esperava 202, recebeu %d %s", resposta.codigoStatus, resposta.corpo)
		}
		return resposta
	}

	t.Run("deve responder igual e nao mandar e-mail quando nao ha conta (RL20)", func(t *testing.T) {
		emailSemConta := gerarNomeUsuarioUnico(t) + "@exemplo.com"
		respostaSemConta := pedirLink(t, emailSemConta)
		// A fila entrega em ordem: quando o e-mail da conta existente chega, o outro ja teria chegado.
		respostaComConta := pedirLink(t, strings.ToUpper(email))
		caixa.aguardarCodigo(t, 1)
		if respostaSemConta != respostaComConta {
			t.Fatalf("respostas diferentes: %+v e %+v", respostaSemConta, respostaComConta)
		}
		if identificadores := prepararCaixaEntrada(t, emailSemConta).listarIdentificadores(t); len(identificadores) != 0 {
			t.Fatalf("esperava nenhum e-mail, recebeu %d", len(identificadores))
		}
	})

	t.Run("deve trocar a senha so com o ultimo link, e uma unica vez (RL20)", func(t *testing.T) {
		codigoCancelado := caixa.aguardarCodigo(t, 1)
		pedirLink(t, email)
		codigo := caixa.aguardarCodigo(t, 2)
		verificarCodigoErro(t, ambiente.enviar(t, http.MethodPost, caminhoSenhaNova, corpoSenhaNova(codigoCancelado, outraSenhaTeste)), http.StatusBadRequest, "LINK_SENHA_INVALIDO")
		verificarCodigoErro(t, ambiente.enviar(t, http.MethodPost, caminhoSenhaNova, corpoSenhaNova(codigo, "curta")), http.StatusBadRequest, "SENHA_INVALIDA")
		if resposta := ambiente.enviar(t, http.MethodPost, caminhoSenhaNova, corpoSenhaNova(codigo, outraSenhaTeste)); resposta.codigoStatus != http.StatusNoContent {
			t.Fatalf("esperava 204, recebeu %d %s", resposta.codigoStatus, resposta.corpo)
		}
		verificarCodigoErro(t, ambiente.enviar(t, http.MethodPost, caminhoSenhaNova, corpoSenhaNova(codigo, senhaTeste)), http.StatusBadRequest, "LINK_SENHA_INVALIDO")
	})

	t.Run("deve entrar so com a senha nova", func(t *testing.T) {
		verificarCodigoErro(t, ambiente.enviar(t, http.MethodPost, "/api/autenticacao/login", corpoLogin(nomeUsuario, senhaTeste)), http.StatusUnauthorized, "CREDENCIAIS_INVALIDAS")
		if resposta := ambiente.enviar(t, http.MethodPost, "/api/autenticacao/login", corpoLogin(nomeUsuario, outraSenhaTeste)); resposta.codigoStatus != http.StatusOK {
			t.Fatalf("esperava 200, recebeu %d %s", resposta.codigoStatus, resposta.corpo)
		}
	})
}
