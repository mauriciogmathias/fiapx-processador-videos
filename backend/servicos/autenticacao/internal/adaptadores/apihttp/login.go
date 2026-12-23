package apihttp

import (
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/dominio"
)

const tipoTokenBearer = "Bearer"

type corpoPedidoLogin struct {
	NomeUsuario string `json:"nomeUsuario"`
	Senha       string `json:"senha"`
}

type corpoTokenAcesso struct {
	Token    string    `json:"token"`
	Tipo     string    `json:"tipo"`
	ExpiraEm time.Time `json:"expiraEm"`
}

// autenticar atende POST /api/autenticacao/login (RL02).
func (api *ApiAutenticacao) autenticar(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	corpoPedido, erro := lerCorpoJson[corpoPedidoLogin](escritorResposta, requisicao)
	if erro != nil || !pedidoLoginRespeitaContrato(corpoPedido) {
		api.escreverCorpoInvalido(escritorResposta)
		return
	}
	tokenAcesso, erro := api.casosDeUso.AutenticarUsuario.Executar(requisicao.Context(), corpoPedido.NomeUsuario, corpoPedido.Senha)
	if erro != nil {
		api.escreverErroCasoDeUso(escritorResposta, requisicao, erro)
		return
	}
	api.escritor.EscreverJson(escritorResposta, http.StatusOK, montarCorpoTokenAcesso(tokenAcesso))
}

func montarCorpoTokenAcesso(tokenAcesso casosdeuso.TokenAcesso) corpoTokenAcesso {
	return corpoTokenAcesso{
		Token:    tokenAcesso.Token,
		Tipo:     tipoTokenBearer,
		ExpiraEm: tokenAcesso.ExpiraEm.UTC(),
	}
}

// pedidoLoginRespeitaContrato exige os dois campos preenchidos e dentro do tamanho maximo do
// contrato; o limite da senha tambem evita calcular o PBKDF2 sobre textos enormes.
func pedidoLoginRespeitaContrato(corpoPedido corpoPedidoLogin) bool {
	quantidadeCaracteresNome := utf8.RuneCountInString(corpoPedido.NomeUsuario)
	quantidadeCaracteresSenha := utf8.RuneCountInString(corpoPedido.Senha)
	return quantidadeCaracteresNome > 0 && quantidadeCaracteresNome <= dominio.TamanhoMaximoNomeUsuario &&
		quantidadeCaracteresSenha > 0 && quantidadeCaracteresSenha <= dominio.TamanhoMaximoSenha
}
