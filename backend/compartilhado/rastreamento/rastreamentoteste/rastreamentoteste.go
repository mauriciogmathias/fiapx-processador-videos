// Package rastreamentoteste guarda em memoria os trechos gravados durante um teste, para os
// adaptadores conferirem o que rastreiam sem conhecer o OpenTelemetry.
package rastreamentoteste

import (
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type Trecho struct {
	Nome                string
	Especie             string
	IdentificadorRastro string
	Identificador       string
	// IdentificadorPai fica vazio no primeiro trecho do rastro.
	IdentificadorPai string
	Falhou           bool
	Atributos        map[string]string
}

type Gravador struct {
	gravador *tracetest.SpanRecorder
}

// GravarTrechos vale para o processo inteiro ate o fim do teste: nao use com t.Parallel.
func GravarTrechos(t *testing.T) *Gravador {
	t.Helper()
	gravador := tracetest.NewSpanRecorder()
	provedorAnterior := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(gravador)))
	t.Cleanup(func() { otel.SetTracerProvider(provedorAnterior) })
	return &Gravador{gravador: gravador}
}

// Encerrados devolve os trechos na ordem em que terminaram.
func (gravador *Gravador) Encerrados() []Trecho {
	var trechos []Trecho
	for _, gravado := range gravador.gravador.Ended() {
		trechos = append(trechos, converterTrecho(gravado))
	}
	return trechos
}

func converterTrecho(gravado sdktrace.ReadOnlySpan) Trecho {
	atributos := map[string]string{}
	for _, atributo := range gravado.Attributes() {
		atributos[string(atributo.Key)] = atributo.Value.AsString()
	}
	return Trecho{
		Nome:                gravado.Name(),
		Especie:             gravado.SpanKind().String(),
		IdentificadorRastro: gravado.SpanContext().TraceID().String(),
		Identificador:       gravado.SpanContext().SpanID().String(),
		IdentificadorPai:    lerIdentificadorPai(gravado.Parent()),
		Falhou:              gravado.Status().Code == codes.Error,
		Atributos:           atributos,
	}
}

func lerIdentificadorPai(pai trace.SpanContext) string {
	if !pai.HasSpanID() {
		return ""
	}
	return pai.SpanID().String()
}
