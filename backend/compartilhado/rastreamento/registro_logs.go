package rastreamento

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel/trace"
)

const campoIdentificadorRastro = "idRastro"

// manipuladorComRastro acrescenta o idRastro as linhas de log gravadas com contexto, para achar no
// log o detalhe de uma falha vista no rastro, e o contrario.
type manipuladorComRastro struct {
	slog.Handler
}

func NovoManipuladorLogs(manipulador slog.Handler) slog.Handler {
	return manipuladorComRastro{Handler: manipulador}
}

func (manipulador manipuladorComRastro) Handle(contexto context.Context, linha slog.Record) error {
	if contextoTrecho := trace.SpanContextFromContext(contexto); contextoTrecho.HasTraceID() {
		linha.AddAttrs(slog.String(campoIdentificadorRastro, contextoTrecho.TraceID().String()))
	}
	return manipulador.Handler.Handle(contexto, linha)
}

func (manipulador manipuladorComRastro) WithAttrs(atributos []slog.Attr) slog.Handler {
	return manipuladorComRastro{Handler: manipulador.Handler.WithAttrs(atributos)}
}

func (manipulador manipuladorComRastro) WithGroup(nome string) slog.Handler {
	return manipuladorComRastro{Handler: manipulador.Handler.WithGroup(nome)}
}
