package apihttp

import (
	"encoding/json/v2"
	"errors"
	"net/http"
)

// Os pedidos de cadastro e login tem poucas centenas de bytes; o limite barra corpos enormes
// antes de qualquer processamento (ADR 0016).
const tamanhoMaximoCorpoBytes = 4 << 10

// O JSON aceita null em qualquer lugar e o decodificador o trata como valor zero; sem esta
// checagem, um corpo null viraria um pedido com todos os campos vazios.
var erroCorpoNulo = errors.New("o corpo e null")

// lerCorpoJson recusa corpo maior que o limite, null, campos desconhecidos (additionalProperties:
// false no contrato), nomes repetidos, UTF-8 invalido e qualquer coisa depois do objeto.
func lerCorpoJson[Corpo any](escritorResposta http.ResponseWriter, requisicao *http.Request) (Corpo, error) {
	var corpoVazio Corpo
	var corpoLido *Corpo
	corpoLimitado := http.MaxBytesReader(escritorResposta, requisicao.Body, tamanhoMaximoCorpoBytes)
	if erro := json.UnmarshalRead(corpoLimitado, &corpoLido, json.RejectUnknownMembers(true)); erro != nil {
		return corpoVazio, erro
	}
	if corpoLido == nil {
		return corpoVazio, erroCorpoNulo
	}
	return *corpoLido, nil
}
