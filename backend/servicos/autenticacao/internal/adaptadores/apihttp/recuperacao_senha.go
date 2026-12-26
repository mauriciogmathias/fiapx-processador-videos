package apihttp

import (
	"errors"
	"net/http"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/casosdeuso"
)

const (
	codigoEnvioIndisponivel   = "ENVIO_INDISPONIVEL"
	mensagemEnvioIndisponivel = "Não foi possível enviar o e-mail agora. Tente de novo em instantes."
)

type corpoPedidoRecuperacaoSenha struct {
	Email string `json:"email"`
}

type corpoPedidoSenhaNova struct {
	Codigo string `json:"codigo"`
	Senha  string `json:"senha"`
}

// pedirRecuperacaoSenha atende POST /api/autenticacao/recuperacao-senha (RL20). O 202 e o mesmo
// com ou sem conta para o e-mail.
func (api *ApiAutenticacao) pedirRecuperacaoSenha(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	corpoPedido, erro := lerCorpoJson[corpoPedidoRecuperacaoSenha](escritorResposta, requisicao)
	if erro != nil {
		api.escreverCorpoInvalido(escritorResposta)
		return
	}
	erro = api.casosDeUso.PedirRecuperacaoSenha.Executar(requisicao.Context(), corpoPedido.Email)
	if errors.Is(erro, casosdeuso.ErroEnvioLinkIndisponivel) {
		api.escritor.EscreverErroIndisponivel(escritorResposta, requisicao, codigoEnvioIndisponivel, mensagemEnvioIndisponivel, erro)
		return
	}
	if erro != nil {
		api.escreverErroCasoDeUso(escritorResposta, requisicao, erro)
		return
	}
	escritorResposta.WriteHeader(http.StatusAccepted)
}

// redefinirSenha atende POST /api/autenticacao/nova-senha (RL20).
func (api *ApiAutenticacao) redefinirSenha(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	corpoPedido, erro := lerCorpoJson[corpoPedidoSenhaNova](escritorResposta, requisicao)
	if erro != nil {
		api.escreverCorpoInvalido(escritorResposta)
		return
	}
	if erro := api.casosDeUso.RedefinirSenha.Executar(requisicao.Context(), corpoPedido.Codigo, corpoPedido.Senha); erro != nil {
		api.escreverErroCasoDeUso(escritorResposta, requisicao, erro)
		return
	}
	escritorResposta.WriteHeader(http.StatusNoContent)
}
