package apihttp

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/mauriciogmathias/fiapx-processador-videos/servicos/autenticacao/internal/dominio"
)

const (
	codigoCorpoInvalido   = "CORPO_INVALIDO"
	mensagemCorpoInvalido = "Não foi possível ler os dados enviados."
	codigoNaoEncontrado   = "NAO_ENCONTRADO"
	mensagemNaoEncontrado = "Rota não encontrada."
)

type respostaErro struct {
	codigoStatus int
	codigo       string
	mensagem     string
}

// respostasErrosDominio traduz cada erro do dominio para o codigo e a mensagem do contrato.
var respostasErrosDominio = []struct {
	erroDominio error
	resposta    respostaErro
}{
	{dominio.ErroNomeUsuarioInvalido, respostaErro{http.StatusBadRequest, "NOME_USUARIO_INVALIDO", fmt.Sprintf(
		"O nome de usuário deve ter de %d a %d caracteres, só com letras minúsculas, números, ponto, hífen ou sublinhado.",
		dominio.TamanhoMinimoNomeUsuario, dominio.TamanhoMaximoNomeUsuario)}},
	{dominio.ErroEmailInvalido, respostaErro{http.StatusBadRequest, "EMAIL_INVALIDO", "Informe um e-mail válido."}},
	{dominio.ErroSenhaInvalida, respostaErro{http.StatusBadRequest, "SENHA_INVALIDA", fmt.Sprintf(
		"A senha deve ter de %d a %d caracteres.", dominio.TamanhoMinimoSenha, dominio.TamanhoMaximoSenha)}},
	{dominio.ErroNomeUsuarioEmUso, respostaErro{http.StatusConflict, "NOME_USUARIO_EM_USO", "Este nome de usuário já está em uso."}},
	{dominio.ErroEmailEmUso, respostaErro{http.StatusConflict, "EMAIL_EM_USO", "Este e-mail já está cadastrado."}},
	// A mesma mensagem para usuario inexistente e senha errada, para nao revelar quem tem conta.
	{dominio.ErroCredenciaisInvalidas, respostaErro{http.StatusUnauthorized, "CREDENCIAIS_INVALIDAS", "Nome de usuário ou senha incorretos."}},
}

func (api *ApiAutenticacao) escreverErroCasoDeUso(escritorResposta http.ResponseWriter, requisicao *http.Request, erro error) {
	for _, respostaConhecida := range respostasErrosDominio {
		if errors.Is(erro, respostaConhecida.erroDominio) {
			resposta := respostaConhecida.resposta
			api.escritor.EscreverErro(escritorResposta, resposta.codigoStatus, resposta.codigo, resposta.mensagem)
			return
		}
	}
	api.escritor.EscreverErroInterno(escritorResposta, requisicao, erro)
}

func (api *ApiAutenticacao) escreverCorpoInvalido(escritorResposta http.ResponseWriter) {
	api.escritor.EscreverErro(escritorResposta, http.StatusBadRequest, codigoCorpoInvalido, mensagemCorpoInvalido)
}

func (api *ApiAutenticacao) responderRotaInexistente(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	api.escritor.EscreverErro(escritorResposta, http.StatusNotFound, codigoNaoEncontrado, mensagemNaoEncontrado)
}
