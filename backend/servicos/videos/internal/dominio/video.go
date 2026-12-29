// Package dominio guarda as regras do servico de videos: a maquina de estados que so anda para
// a frente (ADR 0004, RL06, RL16), os motivos de erro e a validacao do arquivo enviado (RL07,
// RL08). E Go puro, sem HTTP, banco, fila nem armazenamento.
package dominio

import (
	"errors"
	"time"
	"uuid"
)

type Status string

const (
	StatusRecebido    Status = "RECEBIDO"
	StatusProcessando Status = "PROCESSANDO"
	StatusConcluido   Status = "CONCLUIDO"
	StatusErro        Status = "ERRO"
)

var (
	ErroVideoNaoEncontrado = errors.New("video nao encontrado")
	// ErroEnvioRepetido indica que o usuario ja tem um video com o mesmo codigo de envio.
	ErroEnvioRepetido = errors.New("envio repetido")
	// ErroResultadoInvalido indica um evento de conclusao sem o zip ou sem frames.
	ErroResultadoInvalido = errors.New("resultado do processamento invalido")
)

// Dono e o usuario que enviou o video, sempre vindo do token. O e-mail e o nome ficam gravados
// para o pedido de notificacao (ADR 0010).
type Dono struct {
	IdentificadorUsuario uuid.UUID
	NomeUsuario          string
	Email                string
}

type Video struct {
	Identificador uuid.UUID
	Dono          Dono
	// CodigoEnvio vem de quem envia e e o mesmo quando o envio e repetido; zerado se nao veio.
	CodigoEnvio      uuid.UUID
	NomeArquivo      string
	TamanhoBytes     int64
	ChaveObjetoVideo string
	ChaveObjetoZip   string
	Status           Status
	QuantidadeFrames int
	MotivoErro       MotivoErro
	RecebidoEm       time.Time
	AtualizadoEm     time.Time
	// FinalizadoEm fica zerado ate o video chegar a CONCLUIDO ou ERRO.
	FinalizadoEm time.Time
	// VideoOriginalApagadoEm fica zerado enquanto o video enviado estiver no armazenamento.
	VideoOriginalApagadoEm time.Time
	// ArquivosExpiradosEm fica zerado ate a retencao apagar os arquivos (RL15).
	ArquivosExpiradosEm time.Time
}

func NovoVideoRecebido(identificador uuid.UUID, dono Dono, nomeArquivo string, tamanhoBytes int64, chaveObjetoVideo string, agora time.Time) Video {
	return Video{
		Identificador:    identificador,
		Dono:             dono,
		NomeArquivo:      nomeArquivo,
		TamanhoBytes:     tamanhoBytes,
		ChaveObjetoVideo: chaveObjetoVideo,
		Status:           StatusRecebido,
		RecebidoEm:       agora,
		AtualizadoEm:     agora,
	}
}

func (status Status) Final() bool {
	return status == StatusConcluido || status == StatusErro
}

// Cada transicao devolve false quando o evento nao muda nada: repetido ou atrasado. A
// maquina so anda para a frente e aceita pular o PROCESSANDO quando esse evento chega depois
// do resultado; por isso o numero da tentativa dos eventos nao e necessario aqui.

func (video *Video) MarcarProcessando(agora time.Time) bool {
	if video.Status != StatusRecebido {
		return false
	}
	video.Status = StatusProcessando
	video.AtualizadoEm = agora
	return true
}

func (video *Video) MarcarConcluido(chaveObjetoZip string, quantidadeFrames int, agora time.Time) (bool, error) {
	if chaveObjetoZip == "" || quantidadeFrames <= 0 {
		return false, ErroResultadoInvalido
	}
	if video.Status.Final() {
		return false, nil
	}
	video.Status = StatusConcluido
	video.ChaveObjetoZip = chaveObjetoZip
	video.QuantidadeFrames = quantidadeFrames
	video.finalizar(agora)
	return true, nil
}

func (video *Video) MarcarErro(motivo MotivoErro, agora time.Time) (bool, error) {
	if !motivo.Conhecido() {
		return false, ErroMotivoDesconhecido
	}
	if video.Status.Final() {
		return false, nil
	}
	video.Status = StatusErro
	video.MotivoErro = motivo
	video.finalizar(agora)
	return true, nil
}

func (video *Video) finalizar(agora time.Time) {
	video.FinalizadoEm = agora
	video.AtualizadoEm = agora
}

// DisponivelAte e a data em que a retencao apaga o zip, ou o video com ERRO (RL15). So existe
// depois que o video chega a um status final.
func (video Video) DisponivelAte(prazoRetencao time.Duration) (time.Time, bool) {
	if video.FinalizadoEm.IsZero() {
		return time.Time{}, false
	}
	return video.FinalizadoEm.Add(prazoRetencao), true
}

func (video Video) ArquivosExpirados() bool {
	return !video.ArquivosExpiradosEm.IsZero()
}
