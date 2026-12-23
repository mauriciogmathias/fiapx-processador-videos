package apihttp

import (
	"net/http"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/autenticacao/internal/casosdeuso"
)

type corpoPedidoCadastro struct {
	NomeUsuario string `json:"nomeUsuario"`
	Email       string `json:"email"`
	Senha       string `json:"senha"`
}

type corpoUsuarioCadastrado struct {
	Identificador string `json:"id"`
	NomeUsuario   string `json:"nomeUsuario"`
	Email         string `json:"email"`
	corpoTokenAcesso
}

// cadastrar atende POST /api/autenticacao/cadastro (RL01); a resposta ja traz o token, como a do login.
func (api *ApiAutenticacao) cadastrar(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	corpoPedido, erro := lerCorpoJson[corpoPedidoCadastro](escritorResposta, requisicao)
	if erro != nil {
		api.escreverCorpoInvalido(escritorResposta)
		return
	}
	cadastrado, erro := api.casosDeUso.CadastrarUsuario.Executar(requisicao.Context(), casosdeuso.PedidoCadastro{
		NomeUsuario: corpoPedido.NomeUsuario,
		Email:       corpoPedido.Email,
		Senha:       corpoPedido.Senha,
	})
	if erro != nil {
		api.escreverErroCasoDeUso(escritorResposta, requisicao, erro)
		return
	}
	api.escritor.EscreverJson(escritorResposta, http.StatusCreated, corpoUsuarioCadastrado{
		Identificador:    cadastrado.Usuario.Identificador.String(),
		NomeUsuario:      cadastrado.Usuario.NomeUsuario,
		Email:            cadastrado.Usuario.Email,
		corpoTokenAcesso: montarCorpoTokenAcesso(cadastrado.TokenAcesso),
	})
}
