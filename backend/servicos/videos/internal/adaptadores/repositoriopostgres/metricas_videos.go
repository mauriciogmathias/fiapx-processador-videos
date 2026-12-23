package repositoriopostgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/metricas"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const (
	sqlContarVideosPorStatus  = `SELECT status, count(*) FROM videos GROUP BY status`
	sqlContarEventosPendentes = `SELECT count(*) FROM outbox WHERE publicado_em IS NULL`
)

// RegistrarMetricas mostra a situacao dos videos e da outbox (RL12). Os numeros vem do banco, por
// isso todas as replicas mostram os mesmos: o painel usa o maior, e nao a soma.
func RegistrarMetricas(registroMetricas *metricas.Registro, banco *sql.DB) {
	registroMetricas.RegistrarConsulta("fiapx_videos", "Videos guardados, por status.",
		func(contexto context.Context) ([]metricas.Amostra, error) {
			return contarVideosPorStatus(contexto, banco)
		})
	registroMetricas.RegistrarConsulta("fiapx_eventos_pendentes", "Eventos da outbox que o RabbitMQ ainda nao aceitou.",
		func(contexto context.Context) ([]metricas.Amostra, error) {
			return contarEventosPendentes(contexto, banco)
		})
}

func contarVideosPorStatus(contexto context.Context, banco *sql.DB) (amostras []metricas.Amostra, erroFinal error) {
	// O status sem nenhum video tambem aparece, com zero.
	quantidades := map[dominio.Status]float64{
		dominio.StatusRecebido: 0, dominio.StatusProcessando: 0, dominio.StatusConcluido: 0, dominio.StatusErro: 0,
	}
	linhas, erro := banco.QueryContext(contexto, sqlContarVideosPorStatus)
	if erro != nil {
		return nil, fmt.Errorf("contar videos por status: %w", erro)
	}
	defer func() { erroFinal = errors.Join(erroFinal, linhas.Close()) }()
	for linhas.Next() {
		var status dominio.Status
		var quantidade float64
		if erro := linhas.Scan(&status, &quantidade); erro != nil {
			return nil, fmt.Errorf("ler a quantidade de videos: %w", erro)
		}
		quantidades[status] = quantidade
	}
	if erro := linhas.Err(); erro != nil {
		return nil, fmt.Errorf("percorrer as quantidades de videos: %w", erro)
	}
	for status, quantidade := range quantidades {
		amostras = append(amostras, metricas.Amostra{Rotulos: metricas.Rotulos{"status": string(status)}, Valor: quantidade})
	}
	return amostras, nil
}

func contarEventosPendentes(contexto context.Context, banco *sql.DB) ([]metricas.Amostra, error) {
	var quantidade float64
	if erro := banco.QueryRowContext(contexto, sqlContarEventosPendentes).Scan(&quantidade); erro != nil {
		return nil, fmt.Errorf("contar eventos pendentes: %w", erro)
	}
	return []metricas.Amostra{{Valor: quantidade}}, nil
}
