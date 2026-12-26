// Package ferramentasvideo roda o ffprobe e o ffmpeg com exec.CommandContext, sem shell e com
// tempo maximo (ADR 0016). A saida deles so vai para o log do processador, nunca para o usuario
// (RL16).
package ferramentasvideo

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/rastreamento"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/dominio"
)

const (
	tipoFluxoVideo = "video"
	// Nome dos frames como no projeto base: ate 9999 frames, bem acima do maximo de 601.
	modeloNomeFrame = "frame_%04d.png"
	extensaoFrame   = ".png"
	permissaoPasta  = 0o700
	// 1 frame por segundo (RL07). O DVD e algumas cameras gravam com pixel que nao e quadrado: sem
	// ajustar a largura, a imagem sairia achatada em quem ignora a proporcao anotada no PNG. O
	// limite de 4 vezes e para o cabecalho invalido, que pediria uma imagem grande demais.
	filtroFrames = "fps=1,scale=w=round(iw*clip(sar\\,1/4\\,4)):h=ih,setsar=1"
	// O PNG nao perde qualidade em nenhum nivel. O 1 gasta bem menos CPU que o padrao, e o arquivo fica
	// ate uns 20% maior num video pesado (ADR 0018).
	nivelCompressaoPng = "1"
	// Basta para o log explicar a falha sem guardar milhares de linhas de um video corrompido.
	tamanhoMaximoSaidaErro = 4096
	// Depois de matar o processo pelo tempo maximo, espera no maximo isto pelo fim das saidas.
	esperaAposInterrupcao = 5 * time.Second
)

// erroComandoRecusou e a saida com codigo diferente de zero, e nao a morte por sinal (por exemplo,
// o sistema sem memoria), que nao diz nada sobre o arquivo e e sempre temporaria. No ffprobe quer dizer arquivo
// ilegivel; no ffmpeg, depois de o ffprobe aprovar o arquivo, pode ser falta de memoria ou de
// disco, entao e temporaria.
var erroComandoRecusou = errors.New("o comando terminou com erro")

type Configuracao struct {
	ComandoFfprobe      string
	ComandoFfmpeg       string
	TempoMaximoAnalise  time.Duration
	TempoMaximoExtracao time.Duration
}

type FerramentasVideo struct {
	configuracao Configuracao
}

func NovasFerramentasVideo(configuracao Configuracao) *FerramentasVideo {
	return &FerramentasVideo{configuracao: configuracao}
}

// saidaFfprobe e o JSON de "-show_entries format=format_name,duration:stream=codec_type".
type saidaFfprobe struct {
	Formato struct {
		Nome    string `json:"format_name"`
		Duracao string `json:"duration"`
	} `json:"format"`
	Fluxos []struct {
		Tipo string `json:"codec_type"`
	} `json:"streams"`
}

// Analisar devolve dominio.ErroVideoIlegivel quando o ffprobe roda e recusa o arquivo; o tempo
// maximo e o ffprobe que nao roda sao falhas temporarias.
func (ferramentas *FerramentasVideo) Analisar(contexto context.Context, caminhoVideo string) (informacoes dominio.InformacoesVideo, erroFinal error) {
	contexto, trecho := rastreamento.IniciarTrecho(contexto, rastreamento.Interno, "analisar o video com o ffprobe", nil)
	defer func() { trecho.Encerrar(erroFinal != nil, nil) }()
	saida, erro := ferramentas.executar(contexto, ferramentas.configuracao.ComandoFfprobe, ferramentas.configuracao.TempoMaximoAnalise,
		"-v", "error", "-show_entries", "format=format_name,duration:stream=codec_type", "-of", "json", caminhoVideo)
	if errors.Is(erro, erroComandoRecusou) {
		return dominio.InformacoesVideo{}, fmt.Errorf("%w: %w", dominio.ErroVideoIlegivel, erro)
	}
	if erro != nil {
		return dominio.InformacoesVideo{}, erro
	}
	var lida saidaFfprobe
	if erro := json.Unmarshal(saida, &lida); erro != nil {
		return dominio.InformacoesVideo{}, fmt.Errorf("ler a saida do ffprobe: %w", erro)
	}
	return converterInformacoes(lida), nil
}

func converterInformacoes(lida saidaFfprobe) dominio.InformacoesVideo {
	informacoes := dominio.InformacoesVideo{NomeFormato: lida.Formato.Nome}
	for _, fluxo := range lida.Fluxos {
		if fluxo.Tipo == tipoFluxoVideo {
			informacoes.PossuiFluxoVideo = true
		}
	}
	// Sem duracao (ou "N/A"), o limite e conferido depois pela quantidade de frames (RL14).
	if segundos, erro := strconv.ParseFloat(lida.Formato.Duracao, 64); erro == nil {
		informacoes.Duracao = time.Duration(segundos * float64(time.Second))
		informacoes.DuracaoConhecida = true
	}
	return informacoes
}

// ExtrairFrames extrai 1 frame por segundo em PNG (RL07), lendo com o formato aprovado pelo ffprobe.
func (ferramentas *FerramentasVideo) ExtrairFrames(contexto context.Context, caminhoVideo string, informacoes dominio.InformacoesVideo, pastaFrames string, limiteFrames int) (caminhosFrames []string, erroFinal error) {
	contexto, trecho := rastreamento.IniciarTrecho(contexto, rastreamento.Interno, "extrair os frames com o ffmpeg", nil)
	defer func() {
		trecho.Encerrar(erroFinal != nil, rastreamento.Atributos{"quantidadeFrames": strconv.Itoa(len(caminhosFrames))})
	}()
	if erro := os.Mkdir(pastaFrames, permissaoPasta); erro != nil {
		return nil, fmt.Errorf("criar a pasta dos frames: %w", erro)
	}
	// Sem isto o ffmpeg abre uma thread por CPU da maquina, mesmo que o container so possa usar uma, e
	// elas disputam a mesma CPU. O GOMAXPROCS respeita o limite do container, com no minimo 2.
	quantidadeThreads := strconv.Itoa(runtime.GOMAXPROCS(0))
	_, erro := ferramentas.executar(contexto, ferramentas.configuracao.ComandoFfmpeg, ferramentas.configuracao.TempoMaximoExtracao,
		"-nostdin", "-v", "error", "-threads", quantidadeThreads, "-f", informacoes.NomeDemultiplexador(), "-i", caminhoVideo,
		"-vf", filtroFrames, "-frames:v", strconv.Itoa(limiteFrames),
		"-threads", quantidadeThreads, "-compression_level", nivelCompressaoPng, filepath.Join(pastaFrames, modeloNomeFrame))
	if erro != nil {
		// Repetida: se a falha persistir, o limite de entregas leva o video a ERRO.
		return nil, erro
	}
	return listarFrames(pastaFrames)
}

func listarFrames(pastaFrames string) ([]string, error) {
	entradas, erro := os.ReadDir(pastaFrames)
	if erro != nil {
		return nil, fmt.Errorf("listar os frames: %w", erro)
	}
	// O ReadDir ja devolve em ordem de nome, que e a ordem dos frames.
	caminhosFrames := make([]string, 0, len(entradas))
	for _, entrada := range entradas {
		if strings.HasSuffix(entrada.Name(), extensaoFrame) {
			caminhosFrames = append(caminhosFrames, filepath.Join(pastaFrames, entrada.Name()))
		}
	}
	return caminhosFrames, nil
}

// executar roda o comando sem shell; a saida com codigo diferente de zero vira erroComandoRecusou,
// e quem chama decide o que ela significa.
func (ferramentas *FerramentasVideo) executar(contexto context.Context, comando string, tempoMaximo time.Duration, argumentos ...string) ([]byte, error) {
	contextoLimitado, cancelar := context.WithTimeout(contexto, tempoMaximo)
	defer cancelar()
	processo := exec.CommandContext(contextoLimitado, comando, argumentos...)
	processo.WaitDelay = esperaAposInterrupcao
	saidaErro := &saidaLimitada{limite: tamanhoMaximoSaidaErro}
	processo.Stderr = saidaErro
	saida, erro := processo.Output()
	if contextoLimitado.Err() != nil {
		return nil, fmt.Errorf("o %s passou do tempo maximo de %s", filepath.Base(comando), tempoMaximo)
	}
	var erroSaida *exec.ExitError
	if errors.As(erro, &erroSaida) && erroSaida.Exited() {
		return nil, fmt.Errorf("%w: %s saiu com codigo %d: %s", erroComandoRecusou, filepath.Base(comando), erroSaida.ExitCode(), saidaErro.String())
	}
	if erro != nil {
		return nil, fmt.Errorf("rodar o %s: %w", filepath.Base(comando), erro)
	}
	return saida, nil
}

// saidaLimitada guarda so o comeco da saida de erro, que e onde o ffmpeg explica a falha.
type saidaLimitada struct {
	limite   int
	conteudo bytes.Buffer
}

func (saida *saidaLimitada) Write(trecho []byte) (int, error) {
	if espaco := saida.limite - saida.conteudo.Len(); espaco > 0 {
		saida.conteudo.Write(trecho[:min(len(trecho), espaco)])
	}
	return len(trecho), nil
}

func (saida *saidaLimitada) String() string {
	return strings.TrimSpace(saida.conteudo.String())
}
