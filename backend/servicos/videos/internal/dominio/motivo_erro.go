package dominio

import "errors"

// MotivoErro e o codigoMotivo dos eventos (docs/contratos/eventos.md). A mensagem mostrada ao
// usuario sai daqui, nunca da saida do ffmpeg (RL16).
type MotivoErro string

const (
	MotivoVideoIlegivel       MotivoErro = "VIDEO_ILEGIVEL"
	MotivoFormatoNaoPermitido MotivoErro = "FORMATO_NAO_PERMITIDO"
	MotivoDuracaoExcedida     MotivoErro = "DURACAO_EXCEDIDA"
	MotivoFalhaProcessamento  MotivoErro = "FALHA_PROCESSAMENTO"
)

var ErroMotivoDesconhecido = errors.New("motivo de erro desconhecido")

// A duracao e a DURACAO_MAXIMA_VIDEO padrao do processador: mudou la, mude aqui.
var mensagensMotivos = map[MotivoErro]string{
	MotivoVideoIlegivel:       "O arquivo enviado não pôde ser lido como vídeo.",
	MotivoFormatoNaoPermitido: "O formato real do arquivo não é um dos formatos de vídeo aceitos.",
	MotivoDuracaoExcedida:     "O vídeo passa do limite de 10 minutos.",
	MotivoFalhaProcessamento:  "Não foi possível processar o vídeo. Tente enviá-lo de novo.",
}

func (motivo MotivoErro) Conhecido() bool {
	_, conhecido := mensagensMotivos[motivo]
	return conhecido
}

// Mensagem e o texto amigavel do motivo; vazio para um motivo desconhecido.
func (motivo MotivoErro) Mensagem() string {
	return mensagensMotivos[motivo]
}
