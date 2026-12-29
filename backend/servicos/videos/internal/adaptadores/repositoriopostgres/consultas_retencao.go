package repositoriopostgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

// O indice parcial videos_retencao_pendente cobre as duas listagens.
const sqlListarRetencaoVencida = `SELECT id, id_usuario, nome_usuario, email_usuario, nome_arquivo, tamanho_bytes, chave_objeto_video,
    chave_objeto_zip, status, quantidade_frames, codigo_motivo_erro, recebido_em, atualizado_em, finalizado_em,
    video_original_apagado_em, arquivos_expirados_em, codigo_envio
FROM videos
WHERE arquivos_expirados_em IS NULL AND finalizado_em <= $1
ORDER BY finalizado_em, id
LIMIT $2`

const sqlListarOriginaisPendentes = `SELECT id, id_usuario, nome_usuario, email_usuario, nome_arquivo, tamanho_bytes, chave_objeto_video,
    chave_objeto_zip, status, quantidade_frames, codigo_motivo_erro, recebido_em, atualizado_em, finalizado_em,
    video_original_apagado_em, arquivos_expirados_em, codigo_envio
FROM videos
WHERE arquivos_expirados_em IS NULL AND status = 'CONCLUIDO' AND video_original_apagado_em IS NULL
ORDER BY finalizado_em, id
LIMIT $1`

const sqlFiltrarInexistentes = `SELECT candidatos.id
FROM unnest($1::uuid[]) AS candidatos(id)
WHERE NOT EXISTS (SELECT 1 FROM videos WHERE videos.id = candidatos.id)`

const sqlApagarEventosPublicados = `DELETE FROM outbox WHERE publicado_em < $1`

// ConsultasRetencaoPostgres atende a limpeza periodica (ADR 0013).
type ConsultasRetencaoPostgres struct {
	banco *sql.DB
}

func NovasConsultasRetencaoPostgres(banco *sql.DB) *ConsultasRetencaoPostgres {
	return &ConsultasRetencaoPostgres{banco: banco}
}

func (consultas *ConsultasRetencaoPostgres) ListarRetencaoVencida(contexto context.Context, finalizadosAte time.Time, limite int) ([]dominio.Video, error) {
	return consultas.listarVideos(contexto, sqlListarRetencaoVencida, finalizadosAte, limite)
}

func (consultas *ConsultasRetencaoPostgres) ListarOriginaisPendentes(contexto context.Context, limite int) ([]dominio.Video, error) {
	return consultas.listarVideos(contexto, sqlListarOriginaisPendentes, limite)
}

func (consultas *ConsultasRetencaoPostgres) listarVideos(contexto context.Context, consulta string, argumentos ...any) (videos []dominio.Video, erroFinal error) {
	linhas, erro := consultas.banco.QueryContext(contexto, consulta, argumentos...)
	if erro != nil {
		return nil, fmt.Errorf("listar videos da retencao: %w", erro)
	}
	defer func() {
		if erro := linhas.Close(); erro != nil {
			erroFinal = errors.Join(erroFinal, fmt.Errorf("fechar a listagem da retencao: %w", erro))
		}
	}()
	for linhas.Next() {
		video, erro := escanearVideo(linhas)
		if erro != nil {
			return nil, erro
		}
		videos = append(videos, video)
	}
	if erro := linhas.Err(); erro != nil {
		return nil, fmt.Errorf("percorrer a listagem da retencao: %w", erro)
	}
	return videos, nil
}

func (consultas *ConsultasRetencaoPostgres) FiltrarInexistentes(contexto context.Context, identificadores []uuid.UUID) (inexistentes []uuid.UUID, erroFinal error) {
	identificadoresTexto := make([]string, len(identificadores))
	for indice, identificador := range identificadores {
		identificadoresTexto[indice] = identificador.String()
	}
	linhas, erro := consultas.banco.QueryContext(contexto, sqlFiltrarInexistentes, identificadoresTexto)
	if erro != nil {
		return nil, fmt.Errorf("conferir videos existentes: %w", erro)
	}
	defer func() {
		if erro := linhas.Close(); erro != nil {
			erroFinal = errors.Join(erroFinal, fmt.Errorf("fechar a conferencia: %w", erro))
		}
	}()
	for linhas.Next() {
		var identificadorTexto string
		if erro := linhas.Scan(&identificadorTexto); erro != nil {
			return nil, fmt.Errorf("ler identificador inexistente: %w", erro)
		}
		identificador, erro := uuid.Parse(identificadorTexto)
		if erro != nil {
			return nil, fmt.Errorf("ler identificador inexistente: %w", erro)
		}
		inexistentes = append(inexistentes, identificador)
	}
	if erro := linhas.Err(); erro != nil {
		return nil, fmt.Errorf("percorrer a conferencia: %w", erro)
	}
	return inexistentes, nil
}

func (consultas *ConsultasRetencaoPostgres) ApagarEventosPublicadosAntesDe(contexto context.Context, limite time.Time) (int64, error) {
	resultado, erro := consultas.banco.ExecContext(contexto, sqlApagarEventosPublicados, limite)
	if erro != nil {
		return 0, fmt.Errorf("apagar eventos publicados: %w", erro)
	}
	quantidadeApagados, erro := resultado.RowsAffected()
	if erro != nil {
		return 0, fmt.Errorf("contar eventos apagados: %w", erro)
	}
	return quantidadeApagados, nil
}
