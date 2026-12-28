// Package rastreamento isola o OpenTelemetry: cada servico descreve o seu trabalho em trechos, e os
// trechos de um mesmo video, em servicos diferentes, formam um unico rastro (ADR 0022). Sem Iniciar,
// tudo aqui funciona sem gravar nada, como nos testes e com o rastreamento desligado.
package rastreamento

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const (
	nomeInstrumentacao = "github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	// caminhoEnvio e o do protocolo OTLP sobre HTTP.
	caminhoEnvio = "/v1/traces"
	// Os servicos esperam ate 15 s pelas requisicoes em andamento e sao cortados aos 20 s: o envio
	// dos ultimos trechos precisa caber no que sobra, mesmo com o coletor fora do ar.
	tempoMaximoEncerramento = 2 * time.Second
	campoContextoRastro     = "traceparent"
)

// Tipo diz o papel do trecho entre os servicos.
type Tipo int

const (
	Interno Tipo = iota
	Requisicao
	Publicacao
	Consumo
)

var especiesTrecho = map[Tipo]trace.SpanKind{
	Interno:    trace.SpanKindInternal,
	Requisicao: trace.SpanKindServer,
	Publicacao: trace.SpanKindProducer,
	Consumo:    trace.SpanKindConsumer,
}

// AtributoVideo e igual em todos os servicos: a busca por ele acha o rastro do video.
const AtributoVideo = "idVideo"

// Atributos nunca levam nome, e-mail, nome de arquivo nem token: so identificadores e resultados.
type Atributos map[string]string

// Iniciar passa a enviar os trechos ao coletor, em segundo plano. Com o coletor fora do ar, os
// trechos se perdem, e o servico segue sem esperar. Com o endereco vazio, nada e gravado. A funcao
// devolvida envia os ultimos trechos e deve rodar no fim do servico.
func Iniciar(contexto context.Context, enderecoColetor string, nomeServico string, registrador *slog.Logger) (encerrar func(), erro error) {
	if enderecoColetor == "" {
		return func() { /* Desligado: nao ha trechos a enviar */ }, nil
	}
	exportador, erro := otlptracehttp.New(contexto, otlptracehttp.WithEndpointURL(enderecoColetor+caminhoEnvio))
	if erro != nil {
		return nil, fmt.Errorf("preparar o envio do rastreamento: %w", erro)
	}
	nomeReplica, erro := os.Hostname()
	if erro != nil {
		return nil, fmt.Errorf("ler o nome da replica: %w", erro)
	}
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(erro error) {
		registrador.Warn("falha no rastreamento; o servico continua sem ele", "erro", erro)
	}))
	provedor := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exportador),
		sdktrace.WithResource(resource.NewSchemaless(
			attribute.String("service.name", nomeServico),
			attribute.String("service.instance.id", nomeReplica),
		)),
	)
	otel.SetTracerProvider(provedor)
	return func() {
		contextoEncerramento, cancelar := context.WithTimeout(context.WithoutCancel(contexto), tempoMaximoEncerramento)
		defer cancelar()
		if erro := provedor.Shutdown(contextoEncerramento); erro != nil {
			registrador.Warn("os ultimos trechos do rastreamento nao foram enviados", "erro", erro)
		}
	}, nil
}

// Trecho e uma etapa do trabalho, com inicio e fim. Quem o inicia precisa encerra-lo.
type Trecho struct {
	trecho trace.Span
}

// IniciarTrecho abre um trecho dentro do que ja esta no contexto ou, sem nenhum, um rastro novo.
func IniciarTrecho(contexto context.Context, tipo Tipo, nome string, atributos Atributos) (context.Context, *Trecho) {
	contextoTrecho, trecho := otel.Tracer(nomeInstrumentacao).Start(contexto, nome,
		trace.WithSpanKind(especiesTrecho[tipo]), trace.WithAttributes(converterAtributos(atributos)...))
	return contextoTrecho, &Trecho{trecho: trecho}
}

func (trecho *Trecho) Renomear(nome string) {
	trecho.trecho.SetName(nome)
}

// Encerrar guarda so que o trecho falhou: a mensagem do erro pode ter o que nao deve sair do log, que
// tem o mesmo idRastro.
func (trecho *Trecho) Encerrar(falhou bool, atributos Atributos) {
	trecho.trecho.SetAttributes(converterAtributos(atributos)...)
	if falhou {
		trecho.trecho.SetStatus(codes.Error, "")
	}
	trecho.trecho.End()
}

// AnotarTrechoAtual completa o trecho do contexto com o que so se descobre depois de ele comecar.
func AnotarTrechoAtual(contexto context.Context, atributos Atributos) {
	trace.SpanFromContext(contexto).SetAttributes(converterAtributos(atributos)...)
}

func converterAtributos(atributos Atributos) []attribute.KeyValue {
	convertidos := make([]attribute.KeyValue, 0, len(atributos))
	for nome, valor := range atributos {
		convertidos = append(convertidos, attribute.String(nome, valor))
	}
	return convertidos
}

// LerContextoRastro devolve a posicao atual no rastro, no formato do W3C Trace Context, para o rastro
// continuar em outro servico. Devolve vazio sem rastro.
func LerContextoRastro(contexto context.Context) string {
	campos := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(contexto, campos)
	return campos.Get(campoContextoRastro)
}

// ContinuarRastro faz os proximos trechos entrarem no rastro lido por LerContextoRastro. Um valor
// vazio ou invalido devolve o contexto como veio.
func ContinuarRastro(contexto context.Context, contextoRastro string) context.Context {
	return propagation.TraceContext{}.Extract(contexto, propagation.MapCarrier{campoContextoRastro: contextoRastro})
}
