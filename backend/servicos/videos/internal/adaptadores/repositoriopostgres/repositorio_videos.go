// Package repositoriopostgres guarda os videos e a outbox no schema videos do PostgreSQL. Usa so
// database/sql: o driver e escolhido na infraestrutura.
package repositoriopostgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const sqlInserirVideo = `INSERT INTO videos (id, id_usuario, nome_usuario, email_usuario, nome_arquivo, tamanho_bytes,
    chave_objeto_video, status, recebido_em, atualizado_em, codigo_envio)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (id_usuario, codigo_envio) DO NOTHING`

const sqlListarDoUsuario = `SELECT id, id_usuario, nome_usuario, email_usuario, nome_arquivo, tamanho_bytes, chave_objeto_video,
    chave_objeto_zip, status, quantidade_frames, codigo_motivo_erro, recebido_em, atualizado_em, finalizado_em,
    video_original_apagado_em, arquivos_expirados_em, codigo_envio
FROM videos
WHERE id_usuario = $1
ORDER BY recebido_em DESC, id DESC`

// FOR UPDATE trava o video ate o fim da transacao: dois eventos do mesmo video, em consumidores
// diferentes, sao aplicados um depois do outro.
const sqlBuscarParaAlterar = `SELECT id, id_usuario, nome_usuario, email_usuario, nome_arquivo, tamanho_bytes, chave_objeto_video,
    chave_objeto_zip, status, quantidade_frames, codigo_motivo_erro, recebido_em, atualizado_em, finalizado_em,
    video_original_apagado_em, arquivos_expirados_em, codigo_envio
FROM videos
WHERE id = $1
FOR UPDATE`

const sqlBuscarPorIdentificador = `SELECT id, id_usuario, nome_usuario, email_usuario, nome_arquivo, tamanho_bytes, chave_objeto_video,
    chave_objeto_zip, status, quantidade_frames, codigo_motivo_erro, recebido_em, atualizado_em, finalizado_em,
    video_original_apagado_em, arquivos_expirados_em, codigo_envio
FROM videos
WHERE id = $1`

const sqlBuscarPorCodigoEnvio = `SELECT id, id_usuario, nome_usuario, email_usuario, nome_arquivo, tamanho_bytes, chave_objeto_video,
    chave_objeto_zip, status, quantidade_frames, codigo_motivo_erro, recebido_em, atualizado_em, finalizado_em,
    video_original_apagado_em, arquivos_expirados_em, codigo_envio
FROM videos
WHERE id_usuario = $1 AND codigo_envio = $2`

const sqlAtualizarVideo = `UPDATE videos
SET status = $2, chave_objeto_zip = $3, quantidade_frames = $4, codigo_motivo_erro = $5, atualizado_em = $6,
    finalizado_em = $7, video_original_apagado_em = $8, arquivos_expirados_em = $9
WHERE id = $1`

const sqlInserirEvento = `INSERT INTO outbox (id, chave_roteamento, conteudo, contexto_rastro) VALUES ($1, $2, $3, $4)`

type RepositorioVideosPostgres struct {
	banco *sql.DB
}

func NovoRepositorioVideosPostgres(banco *sql.DB) *RepositorioVideosPostgres {
	return &RepositorioVideosPostgres{banco: banco}
}

func (repositorio *RepositorioVideosPostgres) RegistrarRecebido(contexto context.Context, video dominio.Video, evento casosdeuso.EventoSaida) error {
	return executarEmTransacao(contexto, repositorio.banco, func(transacao *sql.Tx) error {
		resultado, erro := transacao.ExecContext(contexto, sqlInserirVideo,
			video.Identificador.String(), video.Dono.IdentificadorUsuario.String(), video.Dono.NomeUsuario, video.Dono.Email,
			video.NomeArquivo, video.TamanhoBytes, video.ChaveObjetoVideo, string(video.Status), video.RecebidoEm, video.AtualizadoEm,
			identificadorOuNulo(video.CodigoEnvio),
		)
		if erro != nil {
			return fmt.Errorf("inserir video: %w", erro)
		}
		quantidadeInseridos, erro := resultado.RowsAffected()
		if erro != nil {
			return fmt.Errorf("contar videos inseridos: %w", erro)
		}
		if quantidadeInseridos == 0 {
			return dominio.ErroEnvioRepetido
		}
		return inserirEventos(contexto, transacao, []casosdeuso.EventoSaida{evento})
	})
}

func (repositorio *RepositorioVideosPostgres) ListarDoUsuario(contexto context.Context, identificadorUsuario uuid.UUID) (videos []dominio.Video, erroFinal error) {
	linhas, erro := repositorio.banco.QueryContext(contexto, sqlListarDoUsuario, identificadorUsuario.String())
	if erro != nil {
		return nil, fmt.Errorf("listar videos: %w", erro)
	}
	defer func() {
		if erro := linhas.Close(); erro != nil {
			erroFinal = errors.Join(erroFinal, fmt.Errorf("fechar a listagem: %w", erro))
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
		return nil, fmt.Errorf("percorrer a listagem: %w", erro)
	}
	return videos, nil
}

func (repositorio *RepositorioVideosPostgres) AlterarVideo(contexto context.Context, identificadorVideo uuid.UUID, alterar casosdeuso.AlteracaoVideo) error {
	return executarEmTransacao(contexto, repositorio.banco, func(transacao *sql.Tx) error {
		video, erro := escanearVideo(transacao.QueryRowContext(contexto, sqlBuscarParaAlterar, identificadorVideo.String()))
		if errors.Is(erro, sql.ErrNoRows) {
			return dominio.ErroVideoNaoEncontrado
		}
		if erro != nil {
			return erro
		}
		alterado, eventosGerados, erro := alterar(&video)
		if erro != nil || !alterado {
			return erro
		}
		if _, erro := transacao.ExecContext(contexto, sqlAtualizarVideo,
			video.Identificador.String(), string(video.Status), textoOuNulo(video.ChaveObjetoZip), inteiroOuNulo(video.QuantidadeFrames),
			textoOuNulo(string(video.MotivoErro)), video.AtualizadoEm, dataOuNula(video.FinalizadoEm),
			dataOuNula(video.VideoOriginalApagadoEm), dataOuNula(video.ArquivosExpiradosEm),
		); erro != nil {
			return fmt.Errorf("atualizar o video: %w", erro)
		}
		return inserirEventos(contexto, transacao, eventosGerados)
	})
}

func (repositorio *RepositorioVideosPostgres) BuscarPorIdentificador(contexto context.Context, identificadorVideo uuid.UUID) (dominio.Video, error) {
	return buscarUm(repositorio.banco.QueryRowContext(contexto, sqlBuscarPorIdentificador, identificadorVideo.String()))
}

func (repositorio *RepositorioVideosPostgres) BuscarPorCodigoEnvio(contexto context.Context, identificadorUsuario uuid.UUID, codigoEnvio uuid.UUID) (dominio.Video, error) {
	return buscarUm(repositorio.banco.QueryRowContext(contexto, sqlBuscarPorCodigoEnvio, identificadorUsuario.String(), codigoEnvio.String()))
}

func buscarUm(linha *sql.Row) (dominio.Video, error) {
	video, erro := escanearVideo(linha)
	if errors.Is(erro, sql.ErrNoRows) {
		return dominio.Video{}, dominio.ErroVideoNaoEncontrado
	}
	return video, erro
}

// inserirEventos guarda tambem a posicao no rastro, para a publicacao, que roda depois, continuar nele
// (ADR 0022).
func inserirEventos(contexto context.Context, transacao *sql.Tx, eventosGerados []casosdeuso.EventoSaida) error {
	contextoRastro := rastreamento.LerContextoRastro(contexto)
	for _, evento := range eventosGerados {
		if _, erro := transacao.ExecContext(contexto, sqlInserirEvento, evento.IdentificadorEvento.String(), evento.ChaveRoteamento, evento.Conteudo,
			sql.NullString{String: contextoRastro, Valid: contextoRastro != ""}); erro != nil {
			return fmt.Errorf("gravar evento %s na outbox: %w", evento.ChaveRoteamento, erro)
		}
	}
	return nil
}
