package metricas

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// Histograma conta duracoes por faixa, para o Prometheus calcular percentis somando todas as
// replicas.
type Histograma struct {
	cabecalho string
	nome      string
	limites   []float64
	trava     sync.Mutex
	series    map[string]*serieHistograma
}

type serieHistograma struct {
	quantidadesPorFaixa []uint64
	soma                float64
	quantidade          uint64
}

// NovoHistograma recebe os limites superiores das faixas, em segundos e em ordem crescente. A faixa
// acima do ultimo limite e criada sozinha.
func (registro *Registro) NovoHistograma(nome string, ajuda string, limites []float64) *Histograma {
	histograma := &Histograma{cabecalho: montarCabecalho(nome, ajuda, "histogram"), nome: nome, limites: limites, series: map[string]*serieHistograma{}}
	registro.familias = append(registro.familias, histograma)
	return histograma
}

// Iniciar mostra a serie com zero desde a subida, como no Contador.
func (histograma *Histograma) Iniciar(rotulos Rotulos) {
	histograma.trava.Lock()
	defer histograma.trava.Unlock()
	histograma.obterSerie(rotulos)
}

func (histograma *Histograma) Observar(duracao time.Duration, rotulos Rotulos) {
	segundos := duracao.Seconds()
	histograma.trava.Lock()
	defer histograma.trava.Unlock()
	serie := histograma.obterSerie(rotulos)
	serie.soma += segundos
	serie.quantidade++
	if faixa, _ := slices.BinarySearch(histograma.limites, segundos); faixa < len(histograma.limites) {
		serie.quantidadesPorFaixa[faixa]++
	}
}

// obterSerie so pode ser chamada com a trava.
func (histograma *Histograma) obterSerie(rotulos Rotulos) *serieHistograma {
	chave := montarRotulos(rotulos)
	serie, existe := histograma.series[chave]
	if !existe {
		serie = &serieHistograma{quantidadesPorFaixa: make([]uint64, len(histograma.limites))}
		histograma.series[chave] = serie
	}
	return serie
}

func (histograma *Histograma) escrever(_ context.Context, saida *bytes.Buffer) error {
	histograma.trava.Lock()
	defer histograma.trava.Unlock()
	saida.WriteString(histograma.cabecalho)
	for _, rotulos := range slices.Sorted(maps.Keys(histograma.series)) {
		serie := histograma.series[rotulos]
		// No formato do Prometheus, cada faixa inclui as anteriores.
		var acumulado uint64
		for faixa, limite := range histograma.limites {
			acumulado += serie.quantidadesPorFaixa[faixa]
			histograma.escreverFaixa(saida, rotulos, formatarNumero(limite), acumulado)
		}
		histograma.escreverFaixa(saida, rotulos, "+Inf", serie.quantidade)
		escreverAmostra(saida, histograma.nome+"_sum", rotulos, serie.soma)
		escreverAmostra(saida, histograma.nome+"_count", rotulos, float64(serie.quantidade))
	}
	return nil
}

func (histograma *Histograma) escreverFaixa(saida *bytes.Buffer, rotulos string, limite string, quantidade uint64) {
	rotulosComLimite := strings.TrimPrefix(rotulos+`,le="`+limite+`"`, ",")
	escreverAmostra(saida, histograma.nome+"_bucket", rotulosComLimite, float64(quantidade))
}
