// Package pontaaponta testa o servico de autenticacao ja rodando (docker compose), pelo HTTP, com
// a chave publica do .env e o banco real. Sem as variaveis abaixo, os testes sao pulados.
package pontaaponta

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/bancodedados"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/tokenacesso"
)

const (
	variavelUrlServico    = "URL_SERVICO_AUTENTICACAO"
	variavelChavePublica  = "CHAVE_PUBLICA_TOKEN"
	variavelUrlBanco      = "URL_BANCO_TESTES"
	senhaTeste            = "uma frase longa e facil de lembrar"
	tempoMaximoRequisicao = 10 * time.Second
	// 6 bytes viram 12 caracteres hexadecimais: "teste." + 12 cabe nos 30 do nome de usuario.
	tamanhoSufixoNomeBytes = 6
	validadeTokenPadrao    = 60 * time.Minute
	// A expiracao e truncada no segundo e o teste leva algum tempo entre o login e a conferencia.
	margemExpiracao = time.Minute
)

type ambientePontaAPonta struct {
	urlServico string
	validador  *tokenacesso.Validador
	banco      *sql.DB
	cliente    *http.Client
}

type respostaHttp struct {
	codigoStatus int
	corpo        string
}

func prepararAmbiente(t *testing.T) ambientePontaAPonta {
	t.Helper()
	urlServico, chavePublicaCodificada, urlBanco := os.Getenv(variavelUrlServico), os.Getenv(variavelChavePublica), os.Getenv(variavelUrlBanco)
	if urlServico == "" || chavePublicaCodificada == "" || urlBanco == "" {
		t.Skipf("defina %s, %s e %s para rodar os testes ponta a ponta", variavelUrlServico, variavelChavePublica, variavelUrlBanco)
	}
	chavePublica, erro := tokenacesso.DecodificarChavePublica(chavePublicaCodificada)
	if erro != nil {
		t.Fatalf("ler a chave publica: %v", erro)
	}
	banco, erro := bancodedados.Abrir(context.Background(), urlBanco)
	if erro != nil {
		t.Fatalf("abrir o banco: %v", erro)
	}
	t.Cleanup(func() {
		if erro := banco.Close(); erro != nil {
			t.Errorf("fechar o banco: %v", erro)
		}
	})
	return ambientePontaAPonta{
		urlServico: urlServico,
		validador:  tokenacesso.NovoValidador(chavePublica, time.Now),
		banco:      banco,
		cliente:    &http.Client{Timeout: tempoMaximoRequisicao},
	}
}

func (ambiente ambientePontaAPonta) enviar(t *testing.T, metodo string, caminho string, corpo string) respostaHttp {
	t.Helper()
	requisicao, erro := http.NewRequest(metodo, ambiente.urlServico+caminho, strings.NewReader(corpo))
	if erro != nil {
		t.Fatalf("montar requisicao: %v", erro)
	}
	requisicao.Header.Set("Content-Type", "application/json")
	resposta, erro := ambiente.cliente.Do(requisicao)
	if erro != nil {
		t.Fatalf("enviar %s %s: %v", metodo, caminho, erro)
	}
	defer func() {
		if erro := resposta.Body.Close(); erro != nil {
			t.Errorf("fechar resposta: %v", erro)
		}
	}()
	corpoResposta, erro := io.ReadAll(resposta.Body)
	if erro != nil {
		t.Fatalf("ler resposta: %v", erro)
	}
	return respostaHttp{codigoStatus: resposta.StatusCode, corpo: string(corpoResposta)}
}

// gerarNomeUsuarioUnico permite rodar os testes varias vezes sobre o mesmo banco.
func gerarNomeUsuarioUnico(t *testing.T) string {
	t.Helper()
	sufixo := make([]byte, tamanhoSufixoNomeBytes)
	if _, erro := rand.Read(sufixo); erro != nil {
		t.Fatalf("gerar sufixo: %v", erro)
	}
	return "teste." + hex.EncodeToString(sufixo)
}

func corpoCadastro(nomeUsuario string, email string) string {
	return `{"nomeUsuario":"` + nomeUsuario + `","email":"` + email + `","senha":"` + senhaTeste + `"}`
}

func corpoLogin(nomeUsuario string, senha string) string {
	return `{"nomeUsuario":"` + nomeUsuario + `","senha":"` + senha + `"}`
}

func verificarCodigoErro(t *testing.T, resposta respostaHttp, statusEsperado int, codigoEsperado string) {
	t.Helper()
	if resposta.codigoStatus != statusEsperado || !strings.Contains(resposta.corpo, `"codigo":"`+codigoEsperado+`"`) {
		t.Fatalf("esperava %d %s, recebeu %d %s", statusEsperado, codigoEsperado, resposta.codigoStatus, resposta.corpo)
	}
}

func TestCadastroELoginPontaAPonta(t *testing.T) {
	ambiente := prepararAmbiente(t)
	nomeUsuario := gerarNomeUsuarioUnico(t)
	email := nomeUsuario + "@exemplo.com"

	var usuarioCadastrado struct {
		Identificador string `json:"id"`
		NomeUsuario   string `json:"nomeUsuario"`
		Email         string `json:"email"`
		Token         string `json:"token"`
	}
	t.Run("deve cadastrar o usuario e devolver 201 com UUID e um token valido", func(t *testing.T) {
		resposta := ambiente.enviar(t, http.MethodPost, "/api/autenticacao/cadastro", corpoCadastro(nomeUsuario, email))
		if resposta.codigoStatus != http.StatusCreated {
			t.Fatalf("esperava 201, recebeu %d %s", resposta.codigoStatus, resposta.corpo)
		}
		if erro := json.Unmarshal([]byte(resposta.corpo), &usuarioCadastrado); erro != nil {
			t.Fatalf("ler corpo: %v", erro)
		}
		if _, erro := uuid.Parse(usuarioCadastrado.Identificador); erro != nil || usuarioCadastrado.NomeUsuario != nomeUsuario || usuarioCadastrado.Email != email {
			t.Fatalf("corpo inesperado: %s", resposta.corpo)
		}
		if identidade, erro := ambiente.validador.Validar(usuarioCadastrado.Token); erro != nil || identidade.IdentificadorUsuario.String() != usuarioCadastrado.Identificador {
			t.Fatalf("token do cadastro: %+v %v", identidade, erro)
		}
	})

	t.Run("deve gravar a senha com PBKDF2 e 600000 iteracoes, nunca em texto", func(t *testing.T) {
		var hashSenha string
		if erro := ambiente.banco.QueryRowContext(context.Background(),
			"SELECT hash_senha FROM autenticacao.usuarios WHERE nome_usuario = $1", nomeUsuario).Scan(&hashSenha); erro != nil {
			t.Fatalf("buscar hash: %v", erro)
		}
		if !strings.HasPrefix(hashSenha, "pbkdf2-sha256$600000$") || strings.Contains(hashSenha, senhaTeste) {
			t.Fatalf("hash fora do formato do ADR 0006: %s", hashSenha)
		}
	})

	t.Run("deve recusar o mesmo nome de usuario com 409", func(t *testing.T) {
		resposta := ambiente.enviar(t, http.MethodPost, "/api/autenticacao/cadastro", corpoCadastro(nomeUsuario, "outro."+email))
		verificarCodigoErro(t, resposta, http.StatusConflict, "NOME_USUARIO_EM_USO")
	})

	t.Run("deve recusar o mesmo e-mail em maiusculas com 409", func(t *testing.T) {
		resposta := ambiente.enviar(t, http.MethodPost, "/api/autenticacao/cadastro", corpoCadastro(gerarNomeUsuarioUnico(t), strings.ToUpper(email)))
		verificarCodigoErro(t, resposta, http.StatusConflict, "EMAIL_EM_USO")
	})

	t.Run("deve fazer login e devolver token valido para a chave publica do .env", func(t *testing.T) {
		resposta := ambiente.enviar(t, http.MethodPost, "/api/autenticacao/login", corpoLogin(nomeUsuario, senhaTeste))
		if resposta.codigoStatus != http.StatusOK {
			t.Fatalf("esperava 200, recebeu %d %s", resposta.codigoStatus, resposta.corpo)
		}
		var tokenAcesso struct {
			Token    string    `json:"token"`
			Tipo     string    `json:"tipo"`
			ExpiraEm time.Time `json:"expiraEm"`
		}
		if erro := json.Unmarshal([]byte(resposta.corpo), &tokenAcesso); erro != nil {
			t.Fatalf("ler corpo: %v", erro)
		}
		identidade, erro := ambiente.validador.Validar(tokenAcesso.Token)
		if erro != nil {
			t.Fatalf("o token nao vale com a chave publica do .env: %v", erro)
		}
		if identidade.IdentificadorUsuario.String() != usuarioCadastrado.Identificador || identidade.NomeUsuario != nomeUsuario || identidade.Email != email {
			t.Fatalf("identidade diferente do cadastro: %+v", identidade)
		}
		tempoAteExpirar := time.Until(tokenAcesso.ExpiraEm)
		if tokenAcesso.Tipo != "Bearer" || tempoAteExpirar > validadeTokenPadrao || tempoAteExpirar < validadeTokenPadrao-margemExpiracao {
			t.Fatalf("tipo ou expiracao inesperados: %s", resposta.corpo)
		}
	})

	t.Run("deve responder igual para senha errada e usuario inexistente", func(t *testing.T) {
		respostaSenhaErrada := ambiente.enviar(t, http.MethodPost, "/api/autenticacao/login", corpoLogin(nomeUsuario, "senha errada"))
		respostaUsuarioInexistente := ambiente.enviar(t, http.MethodPost, "/api/autenticacao/login", corpoLogin(gerarNomeUsuarioUnico(t), senhaTeste))
		verificarCodigoErro(t, respostaSenhaErrada, http.StatusUnauthorized, "CREDENCIAIS_INVALIDAS")
		if respostaUsuarioInexistente != respostaSenhaErrada {
			t.Fatalf("respostas diferentes: %+v e %+v", respostaSenhaErrada, respostaUsuarioInexistente)
		}
	})

	t.Run("deve recusar corpo com campo fora do contrato", func(t *testing.T) {
		resposta := ambiente.enviar(t, http.MethodPost, "/api/autenticacao/login", `{"nomeUsuario":"maria","senha":"x","admin":true}`)
		verificarCodigoErro(t, resposta, http.StatusBadRequest, "CORPO_INVALIDO")
	})
}
