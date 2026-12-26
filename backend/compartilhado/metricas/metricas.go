// Package metricas guarda os numeros de um servico e os entrega ao Prometheus no formato de texto
// 0.0.4 (RL12, ADR 0021). Os nomes seguem prometheus.io/docs/practices/naming.
package metricas

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// O Prometheus 3 recusa a coleta sem este cabecalho.
	tipoConteudo = "text/plain; version=0.0.4; charset=utf-8"
	// Menor que o prazo da coleta (infra/monitoramento/prometheus.yml): com o banco travado, as
	// outras metricas ainda chegam.
	tempoMaximoConsulta = 2 * time.Second
)

// Rotulos separa os valores de uma metrica. So valores de um conjunto pequeno e conhecido: cada
// combinacao vira uma serie no Prometheus, e identificadores ou e-mails nao podem aparecer aqui.
type Rotulos map[string]string

type familia interface {
	escrever(contexto context.Context, saida *bytes.Buffer) error
}

// Registro reune as metricas de um servico, cada uma criada uma unica vez, na subida.
type Registro struct {
	familias []familia
}

func NovoRegistro() *Registro {
	return &Registro{}
}

// NovoManipulador atende GET /metricas, so na rede interna. Uma metrica que falha fica de fora, e
// as outras sao entregues.
func (registro *Registro) NovoManipulador(registrador *slog.Logger) http.HandlerFunc {
	return func(escritorResposta http.ResponseWriter, requisicao *http.Request) {
		var saida bytes.Buffer
		for _, familiaRegistrada := range registro.familias {
			if erro := familiaRegistrada.escrever(requisicao.Context(), &saida); erro != nil {
				registrador.Warn("metrica indisponivel nesta coleta", "erro", erro)
			}
		}
		escritorResposta.Header().Set("Content-Type", tipoConteudo)
		if _, erro := escritorResposta.Write(saida.Bytes()); erro != nil {
			registrador.Warn("falha ao entregar as metricas", "erro", erro)
		}
	}
}

// Contador so aumenta; o Prometheus calcula o ritmo a partir dele.
type Contador struct {
	series *seriesNumericas
}

func (registro *Registro) NovoContador(nome string, ajuda string) *Contador {
	return &Contador{series: registro.novasSeriesNumericas(nome, ajuda, "counter")}
}

// Iniciar mostra a serie com zero desde a subida: sem isso, o Prometheus nao ve o aumento do
// primeiro evento.
func (contador *Contador) Iniciar(rotulos Rotulos) {
	contador.series.somar(rotulos, 0)
}

func (contador *Contador) Incrementar(rotulos Rotulos) {
	contador.series.somar(rotulos, 1)
}

// Medidor sobe e desce, como a quantidade de trabalhos em andamento.
type Medidor struct {
	series *seriesNumericas
}

func (registro *Registro) NovoMedidor(nome string, ajuda string) *Medidor {
	medidor := &Medidor{series: registro.novasSeriesNumericas(nome, ajuda, "gauge")}
	medidor.Somar(0)
	return medidor
}

func (medidor *Medidor) Somar(parcela float64) {
	medidor.series.somar(nil, parcela)
}

type seriesNumericas struct {
	cabecalho string
	nome      string
	trava     sync.Mutex
	valores   map[string]float64
}

func (registro *Registro) novasSeriesNumericas(nome string, ajuda string, tipo string) *seriesNumericas {
	series := &seriesNumericas{cabecalho: montarCabecalho(nome, ajuda, tipo), nome: nome, valores: map[string]float64{}}
	registro.familias = append(registro.familias, series)
	return series
}

func (series *seriesNumericas) somar(rotulos Rotulos, parcela float64) {
	series.trava.Lock()
	defer series.trava.Unlock()
	series.valores[montarRotulos(rotulos)] += parcela
}

func (series *seriesNumericas) escrever(_ context.Context, saida *bytes.Buffer) error {
	series.trava.Lock()
	defer series.trava.Unlock()
	saida.WriteString(series.cabecalho)
	for _, rotulos := range slices.Sorted(maps.Keys(series.valores)) {
		escreverAmostra(saida, series.nome, rotulos, series.valores[rotulos])
	}
	return nil
}

// Amostra e um valor lido na hora da coleta.
type Amostra struct {
	Rotulos Rotulos
	Valor   float64
}

type consulta struct {
	cabecalho string
	nome      string
	consultar func(contexto context.Context) ([]Amostra, error)
}

// RegistrarConsulta le o valor a cada coleta, para o que ja esta guardado em outro lugar, como o
// banco.
func (registro *Registro) RegistrarConsulta(nome string, ajuda string, consultar func(contexto context.Context) ([]Amostra, error)) {
	registro.familias = append(registro.familias, consulta{cabecalho: montarCabecalho(nome, ajuda, "gauge"), nome: nome, consultar: consultar})
}

func (consulta consulta) escrever(contexto context.Context, saida *bytes.Buffer) error {
	contextoLimitado, cancelar := context.WithTimeout(contexto, tempoMaximoConsulta)
	defer cancelar()
	amostras, erro := consulta.consultar(contextoLimitado)
	if erro != nil {
		return fmt.Errorf("consultar %s: %w", consulta.nome, erro)
	}
	saida.WriteString(consulta.cabecalho)
	for _, amostra := range amostras {
		escreverAmostra(saida, consulta.nome, montarRotulos(amostra.Rotulos), amostra.Valor)
	}
	return nil
}

func montarCabecalho(nome string, ajuda string, tipo string) string {
	return fmt.Sprintf("# HELP %s %s\n# TYPE %s %s\n", nome, ajuda, nome, tipo)
}

var protetorValorRotulo = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// montarRotulos ordena os nomes: a mesma combinacao precisa gerar sempre a mesma serie.
func montarRotulos(rotulos Rotulos) string {
	partes := make([]string, 0, len(rotulos))
	for _, nome := range slices.Sorted(maps.Keys(rotulos)) {
		partes = append(partes, nome+`="`+protetorValorRotulo.Replace(rotulos[nome])+`"`)
	}
	return strings.Join(partes, ",")
}

func escreverAmostra(saida *bytes.Buffer, nome string, rotulos string, valor float64) {
	saida.WriteString(nome)
	if rotulos != "" {
		saida.WriteString("{" + rotulos + "}")
	}
	saida.WriteString(" " + formatarNumero(valor) + "\n")
}

func formatarNumero(valor float64) string {
	return strconv.FormatFloat(valor, 'g', -1, 64)
}
