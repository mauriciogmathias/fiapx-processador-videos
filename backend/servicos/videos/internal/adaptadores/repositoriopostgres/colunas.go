package repositoriopostgres

import (
	"database/sql"
	"fmt"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

type leitorLinha interface {
	Scan(destinos ...any) error
}

// escanearVideo segue a ordem das colunas, igual em todos os SELECT de videos; as colunas opcionais vazias viram valor zero no
// dominio e as datas voltam em UTC.
func escanearVideo(linha leitorLinha) (dominio.Video, error) {
	var (
		video                                    dominio.Video
		identificadorTexto, identificadorUsuario string
		status                                   string
		chaveObjetoZip, codigoMotivoErro         sql.NullString
		codigoEnvio                              sql.NullString
		quantidadeFrames                         sql.NullInt64
		finalizadoEm, videoOriginalApagadoEm     sql.NullTime
		arquivosExpiradosEm                      sql.NullTime
	)
	erro := linha.Scan(&identificadorTexto, &identificadorUsuario, &video.Dono.NomeUsuario, &video.Dono.Email, &video.NomeArquivo,
		&video.TamanhoBytes, &video.ChaveObjetoVideo, &chaveObjetoZip, &status, &quantidadeFrames, &codigoMotivoErro,
		&video.RecebidoEm, &video.AtualizadoEm, &finalizadoEm, &videoOriginalApagadoEm, &arquivosExpiradosEm,
		&codigoEnvio)
	if erro != nil {
		return dominio.Video{}, fmt.Errorf("ler video: %w", erro)
	}
	if video.Identificador, erro = uuid.Parse(identificadorTexto); erro != nil {
		return dominio.Video{}, fmt.Errorf("ler identificador do video: %w", erro)
	}
	if video.Dono.IdentificadorUsuario, erro = uuid.Parse(identificadorUsuario); erro != nil {
		return dominio.Video{}, fmt.Errorf("ler identificador do usuario: %w", erro)
	}
	if codigoEnvio.Valid {
		if video.CodigoEnvio, erro = uuid.Parse(codigoEnvio.String); erro != nil {
			return dominio.Video{}, fmt.Errorf("ler codigo do envio: %w", erro)
		}
	}
	video.Status = dominio.Status(status)
	video.ChaveObjetoZip = chaveObjetoZip.String
	video.QuantidadeFrames = int(quantidadeFrames.Int64)
	video.MotivoErro = dominio.MotivoErro(codigoMotivoErro.String)
	video.RecebidoEm = video.RecebidoEm.UTC()
	video.AtualizadoEm = video.AtualizadoEm.UTC()
	video.FinalizadoEm = dataOuZero(finalizadoEm)
	video.VideoOriginalApagadoEm = dataOuZero(videoOriginalApagadoEm)
	video.ArquivosExpiradosEm = dataOuZero(arquivosExpiradosEm)
	return video, nil
}

func dataOuZero(data sql.NullTime) time.Time {
	if !data.Valid {
		return time.Time{}
	}
	return data.Time.UTC()
}

func textoOuNulo(texto string) sql.NullString {
	return sql.NullString{String: texto, Valid: texto != ""}
}

func identificadorOuNulo(identificador uuid.UUID) sql.NullString {
	return sql.NullString{String: identificador.String(), Valid: identificador != uuid.UUID{}}
}

func inteiroOuNulo(inteiro int) sql.NullInt64 {
	return sql.NullInt64{Int64: int64(inteiro), Valid: inteiro != 0}
}

func dataOuNula(data time.Time) sql.NullTime {
	return sql.NullTime{Time: data, Valid: !data.IsZero()}
}
