package casosdeuso

import (
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
)

func novoEventoSaida(tipo string, dadosEvento any, ocorridoEm time.Time) (EventoSaida, error) {
	identificadorEvento := uuid.NewV7()
	conteudo, erro := eventos.Codificar(identificadorEvento, tipo, ocorridoEm, dadosEvento)
	if erro != nil {
		return EventoSaida{}, erro
	}
	return EventoSaida{IdentificadorEvento: identificadorEvento, ChaveRoteamento: tipo, Conteudo: conteudo}, nil
}
