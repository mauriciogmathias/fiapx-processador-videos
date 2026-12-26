package ferramentasvideo

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	// O padrao de TEMPO_MAXIMO_FFMPEG: passar dele interrompe o ffmpeg, e a medicao falha.
	tempoMaximoExtracaoPadrao = 5 * time.Minute
	// Um a mais que os 600 de um video de 10 min, como no caso de uso (RL14).
	limiteFramesVideoLongo = 601
	framesVideoLongo       = 600
)

// BenchmarkExtrairFramesVideoLongo mede um video pesado de 10 min com o ffmpeg de producao (ADR 0018). E um
// benchmark para nao rodar junto com os testes: quem o chama e infra/testes/medir_ffmpeg.sh.
func BenchmarkExtrairFramesVideoLongo(b *testing.B) {
	caminhoVideo := os.Getenv("VIDEO_LONGO_TESTES")
	if caminhoVideo == "" {
		b.Fatal("defina VIDEO_LONGO_TESTES com o caminho do video")
	}
	configuracao := configuracaoTeste()
	configuracao.TempoMaximoExtracao = tempoMaximoExtracaoPadrao
	ferramentas := NovasFerramentasVideo(configuracao)
	for b.Loop() {
		informacoes, erro := ferramentas.Analisar(contexto, caminhoVideo)
		if erro != nil {
			b.Fatal(erro)
		}
		caminhosFrames, erro := ferramentas.ExtrairFrames(contexto, caminhoVideo, informacoes, filepath.Join(b.TempDir(), "frames"), limiteFramesVideoLongo)
		if erro != nil || len(caminhosFrames) != framesVideoLongo {
			b.Fatalf("esperava %d frames, recebeu %d (erro %v)", framesVideoLongo, len(caminhosFrames), erro)
		}
	}
}
