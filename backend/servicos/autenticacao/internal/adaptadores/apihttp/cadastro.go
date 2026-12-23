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
}

// cadastrar atende POST /api/autenticacao/cadastro (RL01).
func (api *ApiAutenticacao) cadastrar(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	corpoPedido, erro := lerCorpoJson[corpoPedidoCadastro](escritorResposta, requisicao)
	if erro != nil {
		api.escreverCorpoInvalido(escritorResposta)
		return
	}
	usuario, erro := api.casosDeUso.CadastrarUsuario.Executar(requisicao.Context(), casosdeuso.PedidoCadastro{
		NomeUsuario: corpoPedido.NomeUsuario,
		Email:       corpoPedido.Email,
		Senha:       corpoPedido.Senha,
	})
	if erro != nil {
		api.escreverErroCasoDeUso(escritorResposta, requisicao, erro)
		return
	}
	api.escritor.EscreverJson(escritorResposta, http.StatusCreated, corpoUsuarioCadastrado{
		Identificador: usuario.Identificador.String(),
		NomeUsuario:   usuario.NomeUsuario,
		Email:         usuario.Email,
	})
}
