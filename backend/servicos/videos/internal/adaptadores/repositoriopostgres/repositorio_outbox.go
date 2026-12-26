package repositoriopostgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/casosdeuso"
)

// SKIP LOCKED deixa varias replicas publicarem ao mesmo tempo sem disputar os mesmos eventos.
const sqlBuscarPendentes = `SELECT id, chave_roteamento, conteudo, contexto_rastro
FROM outbox
WHERE publicado_em IS NULL
ORDER BY criado_em, id
LIMIT $1
FOR UPDATE SKIP LOCKED`

const sqlMarcarPublicados = `UPDATE outbox SET publicado_em = now() WHERE id = ANY($1::uuid[])`

type eventoPendente struct {
	evento         casosdeuso.EventoSaida
	contextoRastro string
}

type RepositorioOutboxPostgres struct {
	banco *sql.DB
}

func NovoRepositorioOutboxPostgres(banco *sql.DB) *RepositorioOutboxPostgres {
	return &RepositorioOutboxPostgres{banco: banco}
}

// PublicarPendentes publica na ordem e para no primeiro evento recusado: ele e os seguintes
// continuam pendentes. Os ja aceitos sao marcados mesmo assim.
func (repositorio *RepositorioOutboxPostgres) PublicarPendentes(contexto context.Context, limite int, publicar func(context.Context, casosdeuso.EventoSaida) error) (int, error) {
	quantidadePublicados := 0
	var erroPublicacao error
	erro := executarEmTransacao(contexto, repositorio.banco, func(transacao *sql.Tx) error {
		pendentes, erro := buscarPendentes(contexto, transacao, limite)
		if erro != nil {
			return erro
		}
		var identificadoresPublicados []string
		for _, pendente := range pendentes {
			if erroPublicacao = publicar(rastreamento.ContinuarRastro(contexto, pendente.contextoRastro), pendente.evento); erroPublicacao != nil {
				break
			}
			identificadoresPublicados = append(identificadoresPublicados, pendente.evento.IdentificadorEvento.String())
		}
		if len(identificadoresPublicados) == 0 {
			return nil
		}
		if _, erro := transacao.ExecContext(contexto, sqlMarcarPublicados, identificadoresPublicados); erro != nil {
			return fmt.Errorf("marcar eventos publicados: %w", erro)
		}
		quantidadePublicados = len(identificadoresPublicados)
		return nil
	})
	if erro != nil {
		return 0, erro
	}
	return quantidadePublicados, erroPublicacao
}

func buscarPendentes(contexto context.Context, transacao *sql.Tx, limite int) (pendentes []eventoPendente, erroFinal error) {
	linhas, erro := transacao.QueryContext(contexto, sqlBuscarPendentes, limite)
	if erro != nil {
		return nil, fmt.Errorf("buscar eventos pendentes: %w", erro)
	}
	defer func() {
		if erro := linhas.Close(); erro != nil {
			erroFinal = errors.Join(erroFinal, fmt.Errorf("fechar a busca de pendentes: %w", erro))
		}
	}()
	for linhas.Next() {
		var identificadorTexto string
		var evento casosdeuso.EventoSaida
		var contextoRastro sql.NullString
		if erro := linhas.Scan(&identificadorTexto, &evento.ChaveRoteamento, &evento.Conteudo, &contextoRastro); erro != nil {
			return nil, fmt.Errorf("ler evento pendente: %w", erro)
		}
		if evento.IdentificadorEvento, erro = uuid.Parse(identificadorTexto); erro != nil {
			return nil, fmt.Errorf("ler identificador do evento: %w", erro)
		}
		pendentes = append(pendentes, eventoPendente{evento: evento, contextoRastro: contextoRastro.String})
	}
	if erro := linhas.Err(); erro != nil {
		return nil, fmt.Errorf("percorrer eventos pendentes: %w", erro)
	}
	return pendentes, nil
}
