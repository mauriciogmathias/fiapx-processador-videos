//go:build carga

package pontaaponta

import (
	"archive/zip"
	"bytes"
	"context"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"
)

// Teste de carga: um pico de envios nao pode perder nenhum pedido (RF05), nem com os servicos caindo
// no meio. A tag "carga" o deixa fora do go test comum e do CI, porque ele derruba containers. Rode
// pelo infra/testes/verificar_carga.sh.
const (
	quantidadeUsuariosPico = 5
	quantidadeVideosPico   = 200
	enviosAoMesmoTempo     = 50
	// Como a pagina, que repete o envio depois de uma falha do servidor
	esperaParaRepetirEnvio   = 5 * time.Second
	tempoMaximoPorEnvio      = 5 * time.Minute
	tempoMaximoProcessamento = 10 * time.Minute
	duracaoQueda             = 10 * time.Second
	tempoMaximoComandoDocker = 3 * time.Minute
	filaInspecao             = "inspecao.mensagens-mortas"
	codigoServicoSaturado    = "SERVICO_SATURADO"
	recusaEnvioInterrompido  = "conexao interrompida"
	statusConcluido          = "CONCLUIDO"
	statusErro               = "ERRO"
	quantidadeFramesUmMinuto = 60
)

// videoUmMinuto tem barras de cor em 1080p (fonte smptehdbars do ffmpeg): ocupa pouco disco, mas da ao
// processador trabalho bastante para o pico chegar mais rapido do que ele termina.
//
//go:embed testdata/video_um_minuto.mp4
var videoUmMinuto []byte

// queda derruba um servico quando o pico chega a certa quantidade de envios aceitos.
type queda struct {
	servico           string
	quantidadeAceitos int
}

// placarEnvios junta o resultado dos envios, feitos em paralelo.
type placarEnvios struct {
	trava sync.Mutex
	// aceitos guarda, por video, o token do dono
	aceitos map[uuid.UUID]string
	// adiados conta as recusas planejadas do servico cheio, que diz quando tentar de novo
	adiados int
	// recusas conta as outras, por motivo
	recusas     map[string]int
	desistencia error
}

func TestCarga(t *testing.T) {
	ambiente := ambientePontaAPonta{
		urlVideos: os.Getenv(variavelUrlVideos), urlAutenticacao: os.Getenv(variavelUrlAutenticacao), urlMailpit: os.Getenv(variavelUrlMailpit),
		cliente: &http.Client{Timeout: tempoMaximoRequisicao},
	}
	if ambiente.urlVideos == "" || ambiente.urlAutenticacao == "" || ambiente.urlMailpit == "" {
		t.Fatalf("defina %s, %s e %s, ou rode infra/testes/verificar_carga.sh", variavelUrlVideos, variavelUrlAutenticacao, variavelUrlMailpit)
	}

	t.Run("deve concluir todos os videos de um pico de envios (RF05)", func(t *testing.T) {
		placar := ambiente.conferirPico(t, nil)
		if len(placar.recusas) != 0 {
			t.Fatalf("sem quedas, o servico so pode adiar envios; recusas: %v", placar.recusas)
		}
	})

	t.Run("deve concluir todos os videos mesmo com servicos derrubados no meio do pico (RF05)", func(t *testing.T) {
		ambiente.conferirPico(t, []queda{
			{servico: "videos", quantidadeAceitos: quantidadeVideosPico / 4},
			{servico: "rabbitmq", quantidadeAceitos: quantidadeVideosPico / 2},
			{servico: "processador", quantidadeAceitos: quantidadeVideosPico * 3 / 4},
		})
	})
}

// conferirPico envia o pico, provoca as quedas e confere que cada video aceito terminou uma unica vez.
func (ambiente ambientePontaAPonta) conferirPico(t *testing.T, quedas []queda) *placarEnvios {
	t.Helper()
	tokens := make([]string, quantidadeUsuariosPico)
	for indice := range tokens {
		tokens[indice] = ambiente.entrarComUsuarioNovo(t)
	}
	mensagensParaInspecao := contarMensagens(t)[filaInspecao]
	inicio := time.Now()

	placar := &placarEnvios{aceitos: map[uuid.UUID]string{}, recusas: map[string]int{}}
	enviosTerminados := ambiente.enviarPico(tokens, placar)
	for _, quedaAtual := range quedas {
		aguardarPor(t, tempoMaximoPorEnvio, func() bool { return placar.contarAceitos() >= quedaAtual.quantidadeAceitos },
			func() string { return "o pico nao chegou a queda de " + quedaAtual.servico })
		derrubarEReerguer(t, quedaAtual.servico)
	}
	<-enviosTerminados
	if placar.desistencia != nil {
		t.Fatalf("um envio nunca foi aceito: %v", placar.desistencia)
	}
	if len(placar.aceitos) != quantidadeVideosPico {
		t.Fatalf("esperava %d envios aceitos, recebeu %d", quantidadeVideosPico, len(placar.aceitos))
	}
	t.Logf("%s: %d envios aceitos, %d adiados com o servico cheio, recusas nas quedas: %v",
		calcularTempoPassado(inicio), len(placar.aceitos), placar.adiados, placar.recusas)

	donos := ambiente.aguardarTodosConcluidos(t, tokens, placar)
	if len(donos) != quantidadeVideosPico {
		t.Errorf("a repeticao dos envios criou videos a mais: %d no lugar de %d", len(donos), quantidadeVideosPico)
	}
	t.Logf("%s: %d videos concluidos", calcularTempoPassado(inicio), len(donos))
	for identificador, token := range donos {
		link := lerLink(t, ambiente.pedirLink(t, token, identificador))
		conferirZipInteiro(t, identificador, ambiente.baixar(t, link.Url).corpo)
	}
	ambiente.conferirUmEmailPorVideo(t, slices.Collect(maps.Keys(donos)), mensagensParaInspecao)
	t.Logf("%s: %d zips completos, um e-mail por video e filas vazias", calcularTempoPassado(inicio), len(donos))
	return placar
}

// enviarPico devolve um canal que fecha quando todos os envios terminam.
func (ambiente ambientePontaAPonta) enviarPico(tokens []string, placar *placarEnvios) <-chan struct{} {
	numeros := make(chan int)
	go func() {
		defer close(numeros)
		for numero := range quantidadeVideosPico {
			numeros <- numero
		}
	}()
	var grupoEnvios sync.WaitGroup
	for range enviosAoMesmoTempo {
		grupoEnvios.Go(func() {
			for numero := range numeros {
				ambiente.enviarAteSerAceito(tokens[numero%len(tokens)], fmt.Sprintf("pico_%03d.mp4", numero), placar)
			}
		})
	}
	terminados := make(chan struct{})
	go func() {
		defer close(terminados)
		grupoEnvios.Wait()
	}()
	return terminados
}

func (ambiente ambientePontaAPonta) enviarAteSerAceito(token string, nomeArquivo string, placar *placarEnvios) {
	limite := time.Now().Add(tempoMaximoPorEnvio)
	// O mesmo em toda repeticao, como a pagina faz
	codigoEnvio := uuid.New()
	for time.Now().Before(limite) {
		requisicao, erro := ambiente.montarEnvio(token, codigoEnvio, nomeArquivo, videoUmMinuto)
		if erro != nil {
			placar.registrarDesistencia(erro)
			return
		}
		resposta, erro := ambiente.executarRequisicao(requisicao)
		if espera := placar.registrarResposta(token, resposta, erro); espera > 0 {
			time.Sleep(espera)
			continue
		}
		return
	}
	placar.registrarDesistencia(fmt.Errorf("%s passou de %s", nomeArquivo, tempoMaximoPorEnvio))
}

// registrarResposta devolve quanto esperar para repetir o envio, ou zero se ele foi aceito.
func (placar *placarEnvios) registrarResposta(token string, resposta respostaHttp, erro error) time.Duration {
	placar.trava.Lock()
	defer placar.trava.Unlock()
	if erro != nil {
		placar.recusas[recusaEnvioInterrompido]++
		return esperaParaRepetirEnvio
	}
	var video videoResposta
	if resposta.codigoStatus == http.StatusAccepted && json.Unmarshal(resposta.corpo, &video) == nil {
		placar.aceitos[video.Identificador] = token
		return 0
	}
	segundos, erro := strconv.Atoi(resposta.cabecalhos.Get("Retry-After"))
	if resposta.codigoStatus == http.StatusServiceUnavailable && strings.Contains(string(resposta.corpo), codigoServicoSaturado) && erro == nil {
		placar.adiados++
		return time.Duration(segundos) * time.Second
	}
	placar.recusas["HTTP "+strconv.Itoa(resposta.codigoStatus)]++
	return esperaParaRepetirEnvio
}

func (placar *placarEnvios) registrarDesistencia(erro error) {
	placar.trava.Lock()
	defer placar.trava.Unlock()
	placar.desistencia = errors.Join(placar.desistencia, erro)
}

func (placar *placarEnvios) contarAceitos() int {
	placar.trava.Lock()
	defer placar.trava.Unlock()
	return len(placar.aceitos)
}

// aguardarTodosConcluidos devolve o token do dono de cada video listado.
func (ambiente ambientePontaAPonta) aguardarTodosConcluidos(t *testing.T, tokens []string, placar *placarEnvios) map[uuid.UUID]string {
	t.Helper()
	donos := map[uuid.UUID]string{}
	quantidadePorStatus := map[string]int{}
	contarPorStatus := func() bool {
		clear(quantidadePorStatus)
		for _, token := range tokens {
			for _, video := range ambiente.listarVideos(t, token) {
				donos[video.Identificador] = token
				quantidadePorStatus[video.Status]++
			}
		}
		if quantidadePorStatus[statusErro] > 0 {
			t.Fatalf("videos validos terminaram em erro: %v", quantidadePorStatus)
		}
		return quantidadePorStatus[statusConcluido] == len(donos)
	}
	contarPorStatus()
	t.Logf("quando os envios terminaram: %v", quantidadePorStatus)
	aguardarPor(t, tempoMaximoProcessamento, contarPorStatus, func() string { return fmt.Sprintf("os videos nao terminaram a tempo: %v", quantidadePorStatus) })
	for identificador := range placar.aceitos {
		if _, listado := donos[identificador]; !listado {
			t.Errorf("o video %s foi aceito e sumiu", identificador)
		}
	}
	return donos
}

// conferirZipInteiro le cada frame ate o fim, o que confere o CRC. Decodificar os milhares de PNG levaria
// minutos, e os testes ponta a ponta ja fazem isso.
func conferirZipInteiro(t *testing.T, identificador uuid.UUID, conteudo []byte) {
	t.Helper()
	leitor, erro := zip.NewReader(bytes.NewReader(conteudo), int64(len(conteudo)))
	if erro != nil || len(leitor.File) != quantidadeFramesUmMinuto {
		t.Fatalf("o zip do video %s nao tem %d frames: %d bytes (erro %v)", identificador, quantidadeFramesUmMinuto, len(conteudo), erro)
	}
	for _, arquivo := range leitor.File {
		frame, erro := arquivo.Open()
		if erro != nil {
			t.Fatalf("abrir %s do video %s: %v", arquivo.Name, identificador, erro)
		}
		_, erro = io.Copy(io.Discard, frame)
		if erro := errors.Join(erro, frame.Close()); erro != nil {
			t.Fatalf("ler %s do video %s: %v", arquivo.Name, identificador, erro)
		}
	}
}

// conferirUmEmailPorVideo so conta os e-mails depois de as filas esvaziarem, para nao perder um repetido.
func (ambiente ambientePontaAPonta) conferirUmEmailPorVideo(t *testing.T, identificadores []uuid.UUID, mensagensParaInspecao int) {
	t.Helper()
	for _, identificador := range identificadores {
		ambiente.aguardarEmail(t, identificador)
	}
	var mensagens map[string]int
	aguardarPor(t, tempoMaximoProcessamento, func() bool {
		mensagens = contarMensagens(t)
		mensagens[filaInspecao] -= mensagensParaInspecao
		for _, quantidade := range mensagens {
			if quantidade != 0 {
				return false
			}
		}
		return true
	}, func() string { return fmt.Sprintf("sobraram mensagens nas filas: %v", mensagens) })
	for _, identificador := range identificadores {
		if quantidade := len(ambiente.buscarEmails(t, identificador)); quantidade != 1 {
			t.Errorf("o video %s gerou %d e-mails", identificador, quantidade)
		}
	}
}

// derrubarEReerguer mata o servico sem encerramento gracioso, como uma falha da maquina.
func derrubarEReerguer(t *testing.T, servico string) {
	t.Helper()
	t.Logf("derrubando %s por %s", servico, duracaoQueda)
	executarCompose(t, "kill", servico)
	time.Sleep(duracaoQueda)
	executarCompose(t, "start", "--wait", servico)
}

func contarMensagens(t *testing.T) map[string]int {
	t.Helper()
	mensagens := map[string]int{}
	linhas := strings.Lines(executarCompose(t, "exec", "-T", "rabbitmq", "rabbitmqctl", "--quiet", "--no-table-headers", "list_queues", "name", "messages"))
	for linha := range linhas {
		nome, quantidade, _ := strings.Cut(strings.TrimSpace(linha), "\t")
		total, erro := strconv.Atoi(quantidade)
		if erro != nil {
			t.Fatalf("ler a quantidade de mensagens em %q: %v", linha, erro)
		}
		mensagens[nome] = total
	}
	return mensagens
}

// executarCompose nao precisa do caminho do projeto: o Docker Compose acha o compose.yaml da raiz.
func executarCompose(t *testing.T, argumentos ...string) string {
	t.Helper()
	contexto, cancelar := context.WithTimeout(t.Context(), tempoMaximoComandoDocker)
	defer cancelar()
	comando := exec.CommandContext(contexto, "docker", append([]string{"compose"}, argumentos...)...)
	var erros strings.Builder
	comando.Stderr = &erros
	saida, erro := comando.Output()
	if erro != nil {
		t.Fatalf("docker compose %s: %v\n%s", strings.Join(argumentos, " "), erro, erros.String())
	}
	return string(saida)
}

func calcularTempoPassado(inicio time.Time) time.Duration {
	return time.Since(inicio).Round(time.Second)
}
