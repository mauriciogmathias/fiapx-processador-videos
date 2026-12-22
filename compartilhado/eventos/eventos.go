// Package eventos define o envelope e as mensagens trocadas pela fila, conforme
// docs/contratos/eventos.md. Todos os servicos usam este pacote, para o contrato ter uma so
// implementacao.
package eventos

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"
	"uuid"
)

// VersaoEnvelope so muda em mudancas incompativeis; campos novos opcionais nao a mudam.
const VersaoEnvelope = 1

// Tipos de evento; cada tipo e tambem a chave de roteamento no exchange fiapx.eventos.
const (
	TipoVideoEnviado          = "video.enviado"
	TipoVideoProcessando      = "video.processando"
	TipoVideoProcessado       = "video.processado"
	TipoVideoFalhou           = "video.falhou"
	TipoNotificacaoSolicitada = "notificacao.solicitada"
	TipoSenhaNovaSolicitada   = "senha-nova.solicitada"
)

// Motivos de falha de um video (codigoMotivo).
const (
	MotivoVideoIlegivel       = "VIDEO_ILEGIVEL"
	MotivoFormatoNaoPermitido = "FORMATO_NAO_PERMITIDO"
	MotivoDuracaoExcedida     = "DURACAO_EXCEDIDA"
	MotivoFalhaProcessamento  = "FALHA_PROCESSAMENTO"
)

// ErroEnvelopeInvalido indica uma mensagem que nunca vai ser processavel: JSON invalido, versao
// desconhecida ou campos obrigatorios ausentes. O consumidor a descarta.
var ErroEnvelopeInvalido = errors.New("envelope de evento invalido")

type Envelope struct {
	IdentificadorEvento uuid.UUID      `json:"idEvento"`
	Tipo                string         `json:"tipo"`
	Versao              int            `json:"versao"`
	OcorridoEm          time.Time      `json:"ocorridoEm"`
	Dados               jsontext.Value `json:"dados"`
}

type VideoEnviado struct {
	IdentificadorVideo uuid.UUID `json:"idVideo"`
	ChaveObjetoVideo   string    `json:"chaveObjetoVideo"`
}

type VideoProcessando struct {
	IdentificadorVideo uuid.UUID `json:"idVideo"`
	Tentativa          int       `json:"tentativa"`
}

type VideoProcessado struct {
	IdentificadorVideo uuid.UUID `json:"idVideo"`
	ChaveObjetoZip     string    `json:"chaveObjetoZip"`
	QuantidadeFrames   int       `json:"quantidadeFrames"`
	TamanhoZipBytes    int64     `json:"tamanhoZipBytes"`
	Tentativa          int       `json:"tentativa"`
}

type VideoFalhou struct {
	IdentificadorVideo uuid.UUID `json:"idVideo"`
	CodigoMotivo       string    `json:"codigoMotivo"`
	Tentativa          int       `json:"tentativa"`
}

// NotificacaoSolicitada pede o aviso de um video finalizado. Status e CONCLUIDO, com os frames e o
// prazo do zip, ou ERRO, com a mensagem.
type NotificacaoSolicitada struct {
	IdentificadorVideo uuid.UUID `json:"idVideo"`
	Email              string    `json:"email"`
	NomeUsuario        string    `json:"nomeUsuario"`
	NomeArquivo        string    `json:"nomeArquivo"`
	Status             string    `json:"status"`
	QuantidadeFrames   int       `json:"quantidadeFrames,omitzero"`
	DisponivelAte      time.Time `json:"disponivelAte,omitzero"`
	Mensagem           string    `json:"mensagem,omitzero"`
}

// SenhaNovaSolicitada pede o e-mail com o link para criar uma senha nova. O link da acesso a conta
// ate vencer ou ser usado: nunca pode ir para o log.
type SenhaNovaSolicitada struct {
	IdentificadorPedido uuid.UUID `json:"idPedido"`
	Email               string    `json:"email"`
	NomeUsuario         string    `json:"nomeUsuario"`
	Link                string    `json:"link"`
	ExpiraEm            time.Time `json:"expiraEm"`
}

// Codificar monta o envelope completo, com a data em UTC, pronto para publicar.
func Codificar(identificadorEvento uuid.UUID, tipo string, ocorridoEm time.Time, dadosEvento any) ([]byte, error) {
	dadosCodificados, erro := json.Marshal(dadosEvento)
	if erro != nil {
		return nil, fmt.Errorf("codificar os dados do evento %s: %w", tipo, erro)
	}
	return json.Marshal(Envelope{
		IdentificadorEvento: identificadorEvento,
		Tipo:                tipo,
		Versao:              VersaoEnvelope,
		OcorridoEm:          ocorridoEm.UTC(),
		Dados:               dadosCodificados,
	})
}

// Decodificar le o envelope e ignora campos que nao conhece, como pede o contrato; os dados
// ficam para LerDados, depois que o consumidor decide o tipo pelo campo tipo.
func Decodificar(conteudo []byte) (Envelope, error) {
	var envelope Envelope
	if erro := json.Unmarshal(conteudo, &envelope); erro != nil {
		return Envelope{}, fmt.Errorf("%w: %w", ErroEnvelopeInvalido, erro)
	}
	if envelope.Versao != VersaoEnvelope {
		return Envelope{}, fmt.Errorf("%w: versao %d desconhecida", ErroEnvelopeInvalido, envelope.Versao)
	}
	if envelope.IdentificadorEvento == uuid.Nil() || envelope.Tipo == "" || len(envelope.Dados) == 0 {
		return Envelope{}, fmt.Errorf("%w: idEvento, tipo e dados sao obrigatorios", ErroEnvelopeInvalido)
	}
	return envelope, nil
}

// LerDados decodifica os dados do envelope no tipo da mensagem, como VideoProcessado.
func (envelope Envelope) LerDados(destino any) error {
	if erro := json.Unmarshal(envelope.Dados, destino); erro != nil {
		return fmt.Errorf("%w: dados do evento %s: %w", ErroEnvelopeInvalido, envelope.Tipo, erro)
	}
	return nil
}
