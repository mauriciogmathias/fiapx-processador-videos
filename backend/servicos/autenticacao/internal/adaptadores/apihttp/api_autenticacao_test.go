package apihttp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/respostahttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

var identificadorMaria = uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30")

var tokenAcessoTeste = casosdeuso.TokenAcesso{
	Token:    "token.assinado.aqui",
	ExpiraEm: time.Date(2026, 12, 20, 13, 0, 0, 0, time.FixedZone("BRT", -3*60*60)),
}

type cadastradorFalso struct {
	erroDevolvido  error
	pedidoRecebido casosdeuso.PedidoCadastro
}

func (cadastrador *cadastradorFalso) Executar(contexto context.Context, pedido casosdeuso.PedidoCadastro) (casosdeuso.UsuarioCadastrado, error) {
	cadastrador.pedidoRecebido = pedido
	if cadastrador.erroDevolvido != nil {
		return casosdeuso.UsuarioCadastrado{}, cadastrador.erroDevolvido
	}
	return casosdeuso.UsuarioCadastrado{
		Usuario:     dominio.Usuario{Identificador: identificadorMaria, NomeUsuario: pedido.NomeUsuario, Email: pedido.Email, HashSenha: "nunca-sai"},
		TokenAcesso: tokenAcessoTeste,
	}, nil
}

type autenticadorFalso struct {
	erroDevolvido error
	foiChamado    bool
}

func (autenticador *autenticadorFalso) Executar(contexto context.Context, nomeUsuario string, senha string) (casosdeuso.TokenAcesso, error) {
	autenticador.foiChamado = true
	if autenticador.erroDevolvido != nil {
		return casosdeuso.TokenAcesso{}, autenticador.erroDevolvido
	}
	return tokenAcessoTeste, nil
}

type solicitadorRecuperacaoFalso struct {
	erroDevolvido error
	emailRecebido string
}

func (solicitador *solicitadorRecuperacaoFalso) Executar(contexto context.Context, email string) error {
	solicitador.emailRecebido = email
	return solicitador.erroDevolvido
}

type redefinidorFalso struct {
	erroDevolvido  error
	codigoRecebido string
	senhaRecebida  string
}

func (redefinidor *redefinidorFalso) Executar(contexto context.Context, codigo string, novaSenha string) error {
	redefinidor.codigoRecebido, redefinidor.senhaRecebida = codigo, novaSenha
	return redefinidor.erroDevolvido
}

type verificadorBancoFalso struct {
	erroDevolvido error
}

func (verificador verificadorBancoFalso) PingContext(contexto context.Context) error {
	return verificador.erroDevolvido
}

type cenarioApi struct {
	cadastrador  *cadastradorFalso
	autenticador *autenticadorFalso
	solicitador  *solicitadorRecuperacaoFalso
	redefinidor  *redefinidorFalso
	rotas        http.Handler
}

func montarCenarioApi(erroBanco error) cenarioApi {
	registrador := slog.New(slog.DiscardHandler)
	cenario := cenarioApi{cadastrador: &cadastradorFalso{}, autenticador: &autenticadorFalso{}, solicitador: &solicitadorRecuperacaoFalso{}, redefinidor: &redefinidorFalso{}}
	api := NovaApiAutenticacao(CasosDeUso{
		CadastrarUsuario: cenario.cadastrador, AutenticarUsuario: cenario.autenticador, PedirRecuperacaoSenha: cenario.solicitador, RedefinirSenha: cenario.redefinidor,
	}, verificadorBancoFalso{erroDevolvido: erroBanco}, respostahttp.NovoEscritor(registrador))
	cenario.rotas = api.Rotas(metricas.NovoRegistro(), registrador)
	return cenario
}

func enviar(rotas http.Handler, metodo string, caminho string, corpo string) *httptest.ResponseRecorder {
	gravador := httptest.NewRecorder()
	rotas.ServeHTTP(gravador, httptest.NewRequest(metodo, caminho, strings.NewReader(corpo)))
	return gravador
}

func verificarResposta(t *testing.T, gravador *httptest.ResponseRecorder, statusEsperado int, corpoEsperado string) {
	t.Helper()
	if gravador.Code != statusEsperado {
		t.Fatalf("esperava status %d, recebeu %d (%s)", statusEsperado, gravador.Code, gravador.Body.String())
	}
	if gravador.Body.String() != corpoEsperado {
		t.Fatalf("corpo inesperado:\n esperado %s\n recebido %s", corpoEsperado, gravador.Body.String())
	}
}

const caminhoCadastro = "/api/autenticacao/cadastro"
const caminhoLogin = "/api/autenticacao/login"
const corpoCadastroValido = `{"nomeUsuario":"maria.silva","email":"maria@exemplo.com","senha":"uma frase longa"}`
const respostaCorpoInvalido = `{"codigo":"CORPO_INVALIDO","mensagem":"Não foi possível ler os dados enviados."}`

func TestRotaCadastro(t *testing.T) {
	t.Run("deve responder 201 com o usuario e o token, sem o hash da senha", func(t *testing.T) {
		cenario := montarCenarioApi(nil)
		gravador := enviar(cenario.rotas, http.MethodPost, caminhoCadastro, corpoCadastroValido)
		verificarResposta(t, gravador, http.StatusCreated,
			`{"id":"0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30","nomeUsuario":"maria.silva","email":"maria@exemplo.com","token":"token.assinado.aqui","tipo":"Bearer","expiraEm":"2026-12-20T16:00:00Z"}`)
		if cenario.cadastrador.pedidoRecebido.Senha != "uma frase longa" {
			t.Fatalf("o pedido nao chegou ao caso de uso: %+v", cenario.cadastrador.pedidoRecebido)
		}
	})

	corposInvalidos := []struct {
		descricao string
		corpo     string
	}{
		{"deve recusar corpo vazio", ""},
		{"deve recusar corpo null", "null"},
		{"deve recusar corpo que e uma lista e nao um objeto", "[]"},
		{"deve recusar corpo que nao e JSON", "nomeUsuario=maria"},
		{"deve recusar campo fora do contrato", `{"nomeUsuario":"maria.silva","email":"maria@exemplo.com","senha":"uma frase longa","admin":true}`},
		{"deve recusar campo repetido", `{"nomeUsuario":"maria.silva","nomeUsuario":"outra","email":"maria@exemplo.com","senha":"uma frase longa"}`},
		{"deve recusar dados depois do objeto", corpoCadastroValido + `{}`},
		{"deve recusar campo com tipo errado", `{"nomeUsuario":123,"email":"maria@exemplo.com","senha":"uma frase longa"}`},
		{"deve recusar corpo maior que 4 KiB", `{"nomeUsuario":"maria.silva","email":"maria@exemplo.com","senha":"` + strings.Repeat("a", 5000) + `"}`},
	}
	for _, caso := range corposInvalidos {
		t.Run(caso.descricao, func(t *testing.T) {
			verificarResposta(t, enviar(montarCenarioApi(nil).rotas, http.MethodPost, caminhoCadastro, caso.corpo), http.StatusBadRequest, respostaCorpoInvalido)
		})
	}

	errosDoCasoDeUso := []struct {
		descricao      string
		erro           error
		statusEsperado int
		codigoEsperado string
	}{
		{"deve responder 400 NOME_USUARIO_INVALIDO", dominio.ErroNomeUsuarioInvalido, http.StatusBadRequest, "NOME_USUARIO_INVALIDO"},
		{"deve responder 400 EMAIL_INVALIDO", dominio.ErroEmailInvalido, http.StatusBadRequest, "EMAIL_INVALIDO"},
		{"deve responder 400 SENHA_INVALIDA", dominio.ErroSenhaInvalida, http.StatusBadRequest, "SENHA_INVALIDA"},
		{"deve responder 409 NOME_USUARIO_EM_USO", dominio.ErroNomeUsuarioEmUso, http.StatusConflict, "NOME_USUARIO_EM_USO"},
		{"deve responder 409 EMAIL_EM_USO", dominio.ErroEmailEmUso, http.StatusConflict, "EMAIL_EM_USO"},
		{"deve responder 500 generico quando o banco falha", errors.New("conexao recusada pelo banco"), http.StatusInternalServerError, "ERRO_INTERNO"},
	}
	for _, caso := range errosDoCasoDeUso {
		t.Run(caso.descricao, func(t *testing.T) {
			cenario := montarCenarioApi(nil)
			cenario.cadastrador.erroDevolvido = caso.erro
			gravador := enviar(cenario.rotas, http.MethodPost, caminhoCadastro, corpoCadastroValido)
			if gravador.Code != caso.statusEsperado || !strings.Contains(gravador.Body.String(), `"codigo":"`+caso.codigoEsperado+`"`) {
				t.Fatalf("esperava %d %s, recebeu %d %s", caso.statusEsperado, caso.codigoEsperado, gravador.Code, gravador.Body.String())
			}
			if strings.Contains(gravador.Body.String(), "conexao recusada") {
				t.Fatal("a causa interna vazou na resposta")
			}
		})
	}

	t.Run("deve trazer os limites do contrato na mensagem de nome de usuario invalido", func(t *testing.T) {
		cenario := montarCenarioApi(nil)
		cenario.cadastrador.erroDevolvido = dominio.ErroNomeUsuarioInvalido
		gravador := enviar(cenario.rotas, http.MethodPost, caminhoCadastro, corpoCadastroValido)
		if !strings.Contains(gravador.Body.String(), "de 3 a 30 caracteres") {
			t.Fatalf("mensagem sem os limites: %s", gravador.Body.String())
		}
	})
}

func TestRotaLogin(t *testing.T) {
	t.Run("deve responder 200 com token, tipo Bearer e expiracao em UTC", func(t *testing.T) {
		gravador := enviar(montarCenarioApi(nil).rotas, http.MethodPost, caminhoLogin, `{"nomeUsuario":"maria.silva","senha":"uma frase longa"}`)
		verificarResposta(t, gravador, http.StatusOK, `{"token":"token.assinado.aqui","tipo":"Bearer","expiraEm":"2026-12-20T16:00:00Z"}`)
	})

	t.Run("deve responder 401 CREDENCIAIS_INVALIDAS", func(t *testing.T) {
		cenario := montarCenarioApi(nil)
		cenario.autenticador.erroDevolvido = dominio.ErroCredenciaisInvalidas
		gravador := enviar(cenario.rotas, http.MethodPost, caminhoLogin, `{"nomeUsuario":"maria.silva","senha":"errada"}`)
		verificarResposta(t, gravador, http.StatusUnauthorized, `{"codigo":"CREDENCIAIS_INVALIDAS","mensagem":"Nome de usuário ou senha incorretos."}`)
	})

	corposInvalidos := []struct {
		descricao string
		corpo     string
	}{
		{"deve recusar login com corpo null", "null"},
		{"deve recusar login sem senha", `{"nomeUsuario":"maria.silva"}`},
		{"deve recusar login com nome vazio", `{"nomeUsuario":"","senha":"uma frase longa"}`},
		{"deve recusar nome com mais de 30 caracteres", `{"nomeUsuario":"` + strings.Repeat("a", 31) + `","senha":"uma frase longa"}`},
		{"deve recusar senha com mais de 128 caracteres sem calcular o hash", `{"nomeUsuario":"maria.silva","senha":"` + strings.Repeat("a", 129) + `"}`},
		{"deve recusar campo fora do contrato", `{"nomeUsuario":"maria.silva","senha":"uma frase longa","lembrar":true}`},
	}
	for _, caso := range corposInvalidos {
		t.Run(caso.descricao, func(t *testing.T) {
			cenario := montarCenarioApi(nil)
			verificarResposta(t, enviar(cenario.rotas, http.MethodPost, caminhoLogin, caso.corpo), http.StatusBadRequest, respostaCorpoInvalido)
			if cenario.autenticador.foiChamado {
				t.Fatal("o caso de uso nao deveria ser chamado")
			}
		})
	}
}

func TestRotasInternasEInexistentes(t *testing.T) {
	t.Run("deve responder 200 na saude com o banco respondendo", func(t *testing.T) {
		verificarResposta(t, enviar(montarCenarioApi(nil).rotas, http.MethodGet, "/saude", ""), http.StatusOK, `{"situacao":"disponivel"}`)
	})

	t.Run("deve medir as rotas pelo padrao do roteador e entregar as metricas (RL12)", func(t *testing.T) {
		rotas := montarCenarioApi(nil).rotas
		enviar(rotas, http.MethodPost, "/api/autenticacao/login", "{")
		gravador := enviar(rotas, http.MethodGet, "/metricas", "")
		if !strings.Contains(gravador.Body.String(), `_count{rota="POST /api/autenticacao/login",status="400"} 1`) {
			t.Fatalf("metricas inesperadas: %d %s", gravador.Code, gravador.Body.String())
		}
	})

	t.Run("deve responder 503 na saude sem o banco", func(t *testing.T) {
		gravador := enviar(montarCenarioApi(errors.New("sem banco")).rotas, http.MethodGet, "/saude", "")
		verificarResposta(t, gravador, http.StatusServiceUnavailable, `{"situacao":"indisponivel"}`)
	})

	rotasInexistentes := []struct {
		descricao string
		metodo    string
		caminho   string
	}{
		{"deve responder 404 JSON para rota desconhecida", http.MethodGet, "/api/autenticacao/usuarios"},
		{"deve responder 404 JSON para metodo nao previsto no login", http.MethodGet, caminhoLogin},
	}
	for _, caso := range rotasInexistentes {
		t.Run(caso.descricao, func(t *testing.T) {
			verificarResposta(t, enviar(montarCenarioApi(nil).rotas, caso.metodo, caso.caminho, ""), http.StatusNotFound,
				`{"codigo":"NAO_ENCONTRADO","mensagem":"Rota não encontrada."}`)
		})
	}
}
