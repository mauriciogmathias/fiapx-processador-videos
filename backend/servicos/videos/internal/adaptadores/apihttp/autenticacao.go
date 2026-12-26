package apihttp

import (
	"context"
	"net/http"
	"strings"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/tokenacesso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const (
	cabecalhoAutorizacao  = "Authorization"
	esquemaAutorizacao    = "Bearer"
	codigoTokenInvalido   = "TOKEN_INVALIDO"
	mensagemTokenInvalido = "Sua sessão expirou. Entre novamente."
)

type chaveIdentidade struct{}

// exigirToken valida o token antes de qualquer rota protegida; o usuario das rotas vem sempre
// do token, nunca da requisicao (ADR 0016).
func (api *ApiVideos) exigirToken(proximo http.Handler) http.Handler {
	return http.HandlerFunc(func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		identidade, erro := api.validador.Validar(extrairToken(requisicao))
		if erro != nil {
			escritorResposta.Header().Set("WWW-Authenticate", esquemaAutorizacao)
			api.escritor.EscreverErro(escritorResposta, http.StatusUnauthorized, codigoTokenInvalido, mensagemTokenInvalido)
			return
		}
		requisicaoComIdentidade := requisicao.WithContext(context.WithValue(requisicao.Context(), chaveIdentidade{}, identidade))
		proximo.ServeHTTP(escritorResposta, requisicaoComIdentidade)
		// O roteador anota a rota na copia, e as metricas a leem na requisicao original.
		requisicao.Pattern = requisicaoComIdentidade.Pattern
	})
}

// extrairToken devolve vazio sem o esquema Bearer, e o validador recusa o vazio.
func extrairToken(requisicao *http.Request) string {
	esquema, token, encontrado := strings.Cut(requisicao.Header.Get(cabecalhoAutorizacao), " ")
	if !encontrado || !strings.EqualFold(esquema, esquemaAutorizacao) {
		return ""
	}
	return strings.TrimSpace(token)
}

// lerDono so e chamado depois de exigirToken, que sempre grava a identidade.
func lerDono(requisicao *http.Request) dominio.Dono {
	identidade := requisicao.Context().Value(chaveIdentidade{}).(tokenacesso.Identidade)
	return dominio.Dono{IdentificadorUsuario: identidade.IdentificadorUsuario, NomeUsuario: identidade.NomeUsuario, Email: identidade.Email}
}
