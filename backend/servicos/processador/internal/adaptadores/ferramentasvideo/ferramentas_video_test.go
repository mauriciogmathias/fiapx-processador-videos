package ferramentasvideo

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/dominio"
)

const (
	comandoFfprobe = "ffprobe"
	comandoFfmpeg  = "ffmpeg"
	// Fonte de teste do proprio ffmpeg: 64x48 a 10 quadros por segundo gera arquivos de poucos KB.
	fonteVideoTeste = "testsrc=duration=%s:size=64x48:rate=10"
	// Muito mais que o tempo maximo dos testes: se a interrupcao falhar, o teste percebe.
	scriptTravado           = "exec sleep 20"
	tempoMaximoTeste        = 200 * time.Millisecond
	esperaMaximaInterrupcao = 10 * time.Second
)

var contexto = context.Background()

func configuracaoTeste() Configuracao {
	return Configuracao{ComandoFfprobe: comandoFfprobe, ComandoFfmpeg: comandoFfmpeg, TempoMaximoAnalise: 30 * time.Second, TempoMaximoExtracao: time.Minute}
}

// exigirFerramentas pula os testes so onde o ffmpeg nao esta instalado; no CI eles rodam num
// container com o ffmpeg do Alpine, o mesmo da imagem do processador.
func exigirFerramentas(t *testing.T) {
	t.Helper()
	for _, comando := range []string{comandoFfprobe, comandoFfmpeg} {
		if _, erro := exec.LookPath(comando); erro != nil {
			t.Skipf("instale o ffmpeg para rodar estes testes: %v", erro)
		}
	}
}

// gerarArquivo cria um arquivo de midia com o ffmpeg a partir de uma fonte de teste.
func gerarArquivo(t *testing.T, nomeArquivo string, argumentos ...string) string {
	t.Helper()
	caminho := filepath.Join(t.TempDir(), nomeArquivo)
	comando := append([]string{"-nostdin", "-v", "error"}, argumentos...)
	if saida, erro := exec.Command(comandoFfmpeg, append(comando, caminho)...).CombinedOutput(); erro != nil {
		t.Fatalf("gerar %s: %v: %s", nomeArquivo, erro, saida)
	}
	return caminho
}

func gerarVideo(t *testing.T, nomeArquivo string, duracao string) string {
	t.Helper()
	return gerarArquivo(t, nomeArquivo, "-f", "lavfi", "-i", strings.Replace(fonteVideoTeste, "%s", duracao, 1), "-pix_fmt", "yuv420p")
}

func lerTamanhoImagem(t *testing.T, caminho string) (int, int) {
	t.Helper()
	conteudo, erro := os.ReadFile(caminho)
	if erro != nil {
		t.Fatal(erro)
	}
	imagem, erro := png.DecodeConfig(bytes.NewReader(conteudo))
	if erro != nil {
		t.Fatalf("ler %s: %v", caminho, erro)
	}
	return imagem.Width, imagem.Height
}

// criarComandoFalso grava um script no lugar do ffprobe ou do ffmpeg, para simular o que eles nao
// fazem quando se pede.
func criarComandoFalso(t *testing.T, script string) string {
	t.Helper()
	caminho := filepath.Join(t.TempDir(), "comando-falso")
	if erro := os.WriteFile(caminho, []byte("#!/bin/sh\n"+script+"\n"), 0o700); erro != nil {
		t.Fatal(erro)
	}
	return caminho
}

// conferirInterrupcao garante que o comando travado foi morto, e nao esperado ate o fim.
func conferirInterrupcao(t *testing.T, inicio time.Time, erro error) {
	t.Helper()
	if erro == nil || errors.Is(erro, dominio.ErroVideoIlegivel) || !strings.Contains(erro.Error(), "tempo maximo") {
		t.Fatalf("esperava erro de tempo maximo, recebeu %v", erro)
	}
	if duracao := time.Since(inicio); duracao > esperaMaximaInterrupcao {
		t.Fatalf("o comando devia ter sido interrompido, mas levou %s", duracao)
	}
}

func TestAnalisar(t *testing.T) {
	exigirFerramentas(t)
	ferramentas := NovasFerramentasVideo(configuracaoTeste())

	t.Run("deve reconhecer o formato, o fluxo de video e a duracao de cada formato aceito (RL07)", func(t *testing.T) {
		formatosEsperados := map[string]string{
			"mp4": "mov,mp4,m4a,3gp,3g2,mj2", "mov": "mov,mp4,m4a,3gp,3g2,mj2", "avi": "avi",
			"mkv": "matroska,webm", "webm": "matroska,webm", "wmv": "asf", "flv": "flv",
		}
		for extensao, formatoEsperado := range formatosEsperados {
			informacoes, erro := ferramentas.Analisar(contexto, gerarVideo(t, "video."+extensao, "3"))
			esperadas := dominio.InformacoesVideo{NomeFormato: formatoEsperado, PossuiFluxoVideo: true, Duracao: 3 * time.Second, DuracaoConhecida: true}
			if erro != nil || informacoes != esperadas {
				t.Errorf("%s: informacoes=%+v erro=%v", extensao, informacoes, erro)
			}
		}
	})

	t.Run("deve informar a duracao desconhecida de um webm gravado sem poder voltar ao inicio, como o do navegador", func(t *testing.T) {
		caminho := filepath.Join(t.TempDir(), "sem_duracao.webm")
		arquivo, erro := os.Create(caminho)
		if erro != nil {
			t.Fatal(erro)
		}
		comando := exec.Command(comandoFfmpeg, "-nostdin", "-v", "error", "-f", "lavfi", "-i", strings.Replace(fonteVideoTeste, "%s", "3", 1), "-f", "webm", "pipe:1")
		comando.Stdout = arquivo
		if erro := errors.Join(comando.Run(), arquivo.Close()); erro != nil {
			t.Fatalf("gerar o webm pelo pipe: %v", erro)
		}
		informacoes, erro := ferramentas.Analisar(contexto, caminho)
		if erro != nil || informacoes.DuracaoConhecida || !informacoes.PossuiFluxoVideo || informacoes.NomeFormato != "matroska,webm" {
			t.Fatalf("informacoes=%+v erro=%v", informacoes, erro)
		}
	})

	t.Run("deve informar que um mp4 so com audio nao tem fluxo de video", func(t *testing.T) {
		informacoes, erro := ferramentas.Analisar(contexto, gerarArquivo(t, "so_audio.m4a", "-f", "lavfi", "-i", "sine=duration=1"))
		if erro != nil || informacoes.PossuiFluxoVideo {
			t.Fatalf("informacoes=%+v erro=%v", informacoes, erro)
		}
	})

	t.Run("deve devolver ErroVideoIlegivel para um texto que nao e video, sem a saida chegar ao dominio", func(t *testing.T) {
		caminho := filepath.Join(t.TempDir(), "texto.mp4")
		if erro := os.WriteFile(caminho, []byte("isto nao e um video"), 0o600); erro != nil {
			t.Fatal(erro)
		}
		if _, erro := ferramentas.Analisar(contexto, caminho); !errors.Is(erro, dominio.ErroVideoIlegivel) || !errors.Is(erro, erroComandoRecusou) {
			t.Fatalf("esperava ErroVideoIlegivel, recebeu %v", erro)
		}
	})

	t.Run("deve tratar como temporario o ffprobe que nao roda", func(t *testing.T) {
		configuracao := configuracaoTeste()
		configuracao.ComandoFfprobe = "ffprobe-que-nao-existe"
		_, erro := NovasFerramentasVideo(configuracao).Analisar(contexto, gerarVideo(t, "video.mp4", "1"))
		if erro == nil || errors.Is(erro, dominio.ErroVideoIlegivel) {
			t.Fatalf("esperava erro temporario, recebeu %v", erro)
		}
	})

	t.Run("deve tratar como temporario o ffprobe que passa do tempo maximo", func(t *testing.T) {
		configuracao := configuracaoTeste()
		configuracao.ComandoFfprobe, configuracao.TempoMaximoAnalise = criarComandoFalso(t, scriptTravado), tempoMaximoTeste
		inicio := time.Now()
		_, erro := NovasFerramentasVideo(configuracao).Analisar(contexto, "video.mp4")
		conferirInterrupcao(t, inicio, erro)
	})

	t.Run("deve tratar como temporario o ffprobe morto por um sinal, como na falta de memoria (RL09)", func(t *testing.T) {
		configuracao := configuracaoTeste()
		configuracao.ComandoFfprobe = criarComandoFalso(t, "kill -9 $$")
		_, erro := NovasFerramentasVideo(configuracao).Analisar(contexto, "video.mp4")
		if erro == nil || errors.Is(erro, dominio.ErroVideoIlegivel) {
			t.Fatalf("esperava erro temporario, recebeu %v", erro)
		}
	})
}

func TestExtrairFrames(t *testing.T) {
	exigirFerramentas(t)
	ferramentas := NovasFerramentasVideo(configuracaoTeste())

	extrair := func(t *testing.T, caminhoVideo string, limiteFrames int) ([]string, string, error) {
		t.Helper()
		informacoes, erro := ferramentas.Analisar(contexto, caminhoVideo)
		if erro != nil {
			t.Fatalf("analisar: %v", erro)
		}
		pastaFrames := filepath.Join(t.TempDir(), "frames")
		caminhosFrames, erro := ferramentas.ExtrairFrames(contexto, caminhoVideo, informacoes, pastaFrames, limiteFrames)
		return caminhosFrames, pastaFrames, erro
	}

	t.Run("deve extrair 1 PNG por segundo, em ordem, de cada formato aceito (RL07)", func(t *testing.T) {
		for _, extensao := range []string{"mp4", "mov", "avi", "mkv", "webm", "wmv", "flv"} {
			caminhosFrames, pastaFrames, erro := extrair(t, gerarVideo(t, "video."+extensao, "3"), 601)
			esperados := []string{filepath.Join(pastaFrames, "frame_0001.png"), filepath.Join(pastaFrames, "frame_0002.png"), filepath.Join(pastaFrames, "frame_0003.png")}
			if erro != nil || strings.Join(caminhosFrames, ",") != strings.Join(esperados, ",") {
				t.Errorf("%s: frames=%v erro=%v", extensao, caminhosFrames, erro)
			}
		}
	})

	t.Run("deve gerar a imagem na proporcao em que o video e exibido (RL07)", func(t *testing.T) {
		casos := []struct {
			nome, tamanhoGravado, proporcaoPixel string
			largura, altura                      int
		}{
			{"pixel quadrado", "128x72", "1", 128, 72},
			{"DVD 16:9, com pixel mais largo", "720x576", "64/45", 1024, 576},
			{"DVD 4:3, com pixel mais estreito", "720x480", "8/9", 640, 480},
			{"proporcao nao informada", "128x72", "0", 128, 72},
			{"proporcao invalida, larga demais", "128x72", "50", 512, 72},
			{"proporcao invalida, estreita demais", "128x72", "1/50", 32, 72},
		}
		for _, caso := range casos {
			caminhoVideo := gerarArquivo(t, "video.mp4", "-f", "lavfi", "-i", "testsrc=duration=1:size="+caso.tamanhoGravado+":rate=10",
				"-vf", "setsar="+caso.proporcaoPixel, "-pix_fmt", "yuv420p")
			caminhosFrames, _, erro := extrair(t, caminhoVideo, 601)
			if erro != nil || len(caminhosFrames) != 1 {
				t.Errorf("%s: frames=%v erro=%v", caso.nome, caminhosFrames, erro)
				continue
			}
			if largura, altura := lerTamanhoImagem(t, caminhosFrames[0]); largura != caso.largura || altura != caso.altura {
				t.Errorf("%s: esperava %dx%d, recebeu %dx%d", caso.nome, caso.largura, caso.altura, largura, altura)
			}
		}
	})

	t.Run("deve parar no limite de frames, que serve para detectar o video longo demais", func(t *testing.T) {
		caminhosFrames, _, erro := extrair(t, gerarVideo(t, "video.mp4", "10"), 4)
		if erro != nil || len(caminhosFrames) != 4 {
			t.Fatalf("esperava 4 frames, recebeu %d (erro %v)", len(caminhosFrames), erro)
		}
	})

	t.Run("deve ler com o formato aprovado e falhar, como temporario, se o arquivo nao for desse formato", func(t *testing.T) {
		caminhoVideo := gerarVideo(t, "video.mp4", "1")
		informacoesAvi := dominio.InformacoesVideo{NomeFormato: "avi", PossuiFluxoVideo: true}
		_, erro := ferramentas.ExtrairFrames(contexto, caminhoVideo, informacoesAvi, filepath.Join(t.TempDir(), "frames"), 601)
		if !errors.Is(erro, erroComandoRecusou) || errors.Is(erro, dominio.ErroVideoIlegivel) {
			t.Fatalf("esperava a recusa do ffmpeg como erro temporario, recebeu %v", erro)
		}
	})

	t.Run("deve interromper o ffmpeg que passa do tempo maximo", func(t *testing.T) {
		configuracao := configuracaoTeste()
		configuracao.ComandoFfmpeg, configuracao.TempoMaximoExtracao = criarComandoFalso(t, scriptTravado), tempoMaximoTeste
		inicio := time.Now()
		_, erro := NovasFerramentasVideo(configuracao).ExtrairFrames(contexto, "video.mp4", dominio.InformacoesVideo{NomeFormato: "avi"}, filepath.Join(t.TempDir(), "frames"), 601)
		conferirInterrupcao(t, inicio, erro)
	})

	t.Run("deve falhar sem rodar o ffmpeg quando a pasta dos frames ja existe", func(t *testing.T) {
		pastaExistente := t.TempDir()
		_, erro := ferramentas.ExtrairFrames(contexto, gerarVideo(t, "video.mp4", "1"), dominio.InformacoesVideo{NomeFormato: "avi"}, pastaExistente, 601)
		if !errors.Is(erro, os.ErrExist) {
			t.Fatalf("esperava os.ErrExist, recebeu %v", erro)
		}
	})
}

func TestSaidaLimitada(t *testing.T) {
	t.Run("deve guardar so o comeco da saida e aceitar o resto sem erro", func(t *testing.T) {
		saida := &saidaLimitada{limite: 5}
		for _, trecho := range []string{"abc", "defgh", "ijk"} {
			if escritos, erro := saida.Write([]byte(trecho)); erro != nil || escritos != len(trecho) {
				t.Fatalf("escritos=%d erro=%v", escritos, erro)
			}
		}
		if saida.String() != "abcde" {
			t.Fatalf("esperava abcde, recebeu %q", saida.String())
		}
	})
}
