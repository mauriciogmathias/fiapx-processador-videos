// Package apihttp expoe o cadastro, o login e a recuperacao de senha conforme
// docs/contratos/openapi/autenticacao.yaml, alem da rota interna GET /saude.
package apihttp

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/respostahttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/servidorhttp"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/casosdeuso"
)

type cadastradorUsuarios interface {
	Executar(contexto context.Context, pedido casosdeuso.PedidoCadastro) (casosdeuso.UsuarioCadastrado, error)
}

type autenticadorUsuarios interface {
	Executar(contexto context.Context, nomeUsuario string, senha string) (casosdeuso.TokenAcesso, error)
}

type solicitadorRecuperacaoSenha interface {
	Executar(contexto context.Context, email string) error
}

type redefinidorSenha interface {
	Executar(contexto context.Context, codigo string, novaSenha string) error
}

type CasosDeUso struct {
	CadastrarUsuario      cadastradorUsuarios
	AutenticarUsuario     autenticadorUsuarios
	PedirRecuperacaoSenha solicitadorRecuperacaoSenha
	RedefinirSenha        redefinidorSenha
}

type ApiAutenticacao struct {
	casosDeUso       CasosDeUso
	verificadorBanco servidorhttp.VerificadorDependencia
	escritor         *respostahttp.Escritor
}

func NovaApiAutenticacao(casosDeUso CasosDeUso, verificadorBanco servidorhttp.VerificadorDependencia, escritor *respostahttp.Escritor) *ApiAutenticacao {
	return &ApiAutenticacao{casosDeUso: casosDeUso, verificadorBanco: verificadorBanco, escritor: escritor}
}

// Rotas lista cada rota explicitamente; qualquer outra responde 404 no formato de erro comum.
func (api *ApiAutenticacao) Rotas(registroMetricas *metricas.Registro, registrador *slog.Logger) http.Handler {
	roteador := http.NewServeMux()
	roteador.HandleFunc("POST /api/autenticacao/cadastro", api.cadastrar)
	roteador.HandleFunc("POST /api/autenticacao/login", api.autenticar)
	roteador.HandleFunc("POST /api/autenticacao/recuperacao-senha", api.pedirRecuperacaoSenha)
	roteador.HandleFunc("POST /api/autenticacao/nova-senha", api.redefinirSenha)
	roteador.Handle("GET /saude", servidorhttp.NovoManipuladorSaude(api.verificadorBanco, api.escritor))
	roteador.Handle("GET /metricas", registroMetricas.NovoManipulador(registrador))
	roteador.HandleFunc("/", api.escritor.ResponderRotaInexistente)
	return servidorhttp.RastrearRequisicoes(servidorhttp.RegistrarRequisicoes(registrador, servidorhttp.MedirRequisicoes(registroMetricas, roteador)))
}
