// Package respostahttp escreve as respostas JSON da API, com o corpo de erro comum a todos os
// servicos (docs/contratos/README.md): um codigo estavel e uma mensagem para o usuario.
package respostahttp

import (
	"encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
)

type CorpoErro struct {
	Codigo   string `json:"codigo"`
	Mensagem string `json:"mensagem"`
}

const (
	CodigoErroInterno     = "ERRO_INTERNO"
	mensagemErroInterno   = "Ocorreu um erro inesperado. Tente novamente em instantes."
	CodigoNaoEncontrado   = "NAO_ENCONTRADO"
	mensagemNaoEncontrado = "Rota não encontrada."
)

// Escritor registra no log as falhas de escrita, que nao tem mais como chegar ao cliente.
type Escritor struct {
	registrador *slog.Logger
}

func NovoEscritor(registrador *slog.Logger) *Escritor {
	return &Escritor{registrador: registrador}
}

func (escritor *Escritor) EscreverJson(escritorResposta http.ResponseWriter, codigoStatus int, corpo any) {
	escritorResposta.Header().Set("Content-Type", "application/json; charset=utf-8")
	escritorResposta.WriteHeader(codigoStatus)
	if erro := json.MarshalWrite(escritorResposta, corpo); erro != nil {
		escritor.registrador.Warn("falha ao escrever a resposta JSON", "erro", erro)
	}
}

func (escritor *Escritor) EscreverErro(escritorResposta http.ResponseWriter, codigoStatus int, codigo string, mensagem string) {
	escritor.EscreverJson(escritorResposta, codigoStatus, CorpoErro{Codigo: codigo, Mensagem: mensagem})
}

// EscreverErroInterno registra a causa no log e devolve ao cliente so uma mensagem generica.
func (escritor *Escritor) EscreverErroInterno(escritorResposta http.ResponseWriter, requisicao *http.Request, causa error) {
	escritor.registrador.ErrorContext(requisicao.Context(), "erro interno", "metodo", requisicao.Method, "caminho", requisicao.URL.Path, "erro", causa)
	escritor.EscreverErro(escritorResposta, http.StatusInternalServerError, CodigoErroInterno, mensagemErroInterno)
}

// EscreverErroIndisponivel responde 503 quando uma dependencia esta fora do ar e vale tentar de
// novo; a causa vai so para o log.
func (escritor *Escritor) EscreverErroIndisponivel(escritorResposta http.ResponseWriter, requisicao *http.Request, codigo string, mensagem string, causa error) {
	escritor.registrador.WarnContext(requisicao.Context(), "dependencia indisponivel", "metodo", requisicao.Method, "caminho", requisicao.URL.Path, "erro", causa)
	escritor.EscreverErro(escritorResposta, http.StatusServiceUnavailable, codigo, mensagem)
}

// ResponderRotaInexistente atende o "/" de cada roteador: qualquer rota fora do contrato
// responde 404 no formato de erro comum.
func (escritor *Escritor) ResponderRotaInexistente(escritorResposta http.ResponseWriter, requisicao *http.Request) {
	escritor.EscreverErro(escritorResposta, http.StatusNotFound, CodigoNaoEncontrado, mensagemNaoEncontrado)
}

// TransmitirConteudo copia o conteudo para a resposta, cujos cabecalhos ja foram definidos, e o
// fecha. Uma falha no meio, como o cliente desistir do download, so pode ir para o log: o status
// ja saiu. O HEAD, que o roteador atende junto com o GET, recebe so os cabecalhos: o servidor
// descartaria o corpo, e copiar leria o arquivo inteiro do armazenamento a toa.
func (escritor *Escritor) TransmitirConteudo(escritorResposta http.ResponseWriter, requisicao *http.Request, conteudo io.ReadCloser) {
	escritorResposta.WriteHeader(http.StatusOK)
	if requisicao.Method != http.MethodHead {
		if _, erro := io.Copy(escritorResposta, conteudo); erro != nil {
			escritor.registrador.WarnContext(requisicao.Context(), "falha ao transmitir o conteudo", "caminho", requisicao.URL.Path, "erro", erro)
		}
	}
	if erro := conteudo.Close(); erro != nil {
		escritor.registrador.WarnContext(requisicao.Context(), "falha ao fechar o conteudo transmitido", "caminho", requisicao.URL.Path, "erro", erro)
	}
}
