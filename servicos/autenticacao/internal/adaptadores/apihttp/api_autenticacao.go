// Package apihttp expoe o cadastro e o login conforme docs/contratos/openapi/autenticacao.yaml,
// alem da rota interna GET /saude.
package apihttp

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/respostahttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/compartilhado/servidorhttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/autenticacao/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/autenticacao/internal/dominio"
)

type cadastradorUsuarios interface {
	Executar(contexto context.Context, pedido casosdeuso.PedidoCadastro) (dominio.Usuario, error)
}

type autenticadorUsuarios interface {
	Executar(contexto context.Context, nomeUsuario string, senha string) (casosdeuso.TokenAcesso, error)
}

// VerificadorBanco confirma que o banco responde; usado pela rota de saude.
type VerificadorBanco interface {
	PingContext(contexto context.Context) error
}

type ApiAutenticacao struct {
	cadastrarUsuario  cadastradorUsuarios
	autenticarUsuario autenticadorUsuarios
	verificadorBanco  VerificadorBanco
	escritor          *respostahttp.Escritor
}

func NovaApiAutenticacao(cadastrarUsuario cadastradorUsuarios, autenticarUsuario autenticadorUsuarios, verificadorBanco VerificadorBanco, escritor *respostahttp.Escritor) *ApiAutenticacao {
	return &ApiAutenticacao{
		cadastrarUsuario:  cadastrarUsuario,
		autenticarUsuario: autenticarUsuario,
		verificadorBanco:  verificadorBanco,
		escritor:          escritor,
	}
}

// Rotas lista cada rota explicitamente; qualquer outra responde 404 no formato de erro comum.
func (api *ApiAutenticacao) Rotas(registrador *slog.Logger) http.Handler {
	roteador := http.NewServeMux()
	roteador.HandleFunc("POST /api/autenticacao/cadastro", api.cadastrar)
	roteador.HandleFunc("POST /api/autenticacao/login", api.autenticar)
	roteador.HandleFunc("GET /saude", api.informarSaude)
	roteador.HandleFunc("/", api.responderRotaInexistente)
	return servidorhttp.RegistrarRequisicoes(registrador, roteador)
}
