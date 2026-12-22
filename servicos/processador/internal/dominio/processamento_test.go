package dominio

import (
	"errors"
	"testing"
	"time"
	"uuid"
)

var limitesTeste = LimitesProcessamento{DuracaoMaxima: 10 * time.Minute}

func informacoesValidas() InformacoesVideo {
	return InformacoesVideo{NomeFormato: "mov,mp4,m4a,3gp,3g2,mj2", PossuiFluxoVideo: true, Duracao: 3 * time.Second, DuracaoConhecida: true}
}

func TestVerificarVideo(t *testing.T) {
	t.Run("deve aceitar todos os formatos do envio (RL07)", func(t *testing.T) {
		for _, nomeFormato := range []string{"mov,mp4,m4a,3gp,3g2,mj2", "avi", "matroska,webm", "asf", "flv"} {
			informacoes := informacoesValidas()
			informacoes.NomeFormato = nomeFormato
			if erro := limitesTeste.VerificarVideo(informacoes); erro != nil {
				t.Errorf("o formato %q devia ser aceito: %v", nomeFormato, erro)
			}
		}
	})

	t.Run("deve recusar um formato real fora da lista mesmo com fluxo de video", func(t *testing.T) {
		informacoes := informacoesValidas()
		informacoes.NomeFormato = "gif"
		if erro := limitesTeste.VerificarVideo(informacoes); !errors.Is(erro, ErroFormatoNaoPermitido) {
			t.Fatalf("esperava ErroFormatoNaoPermitido, recebeu %v", erro)
		}
	})

	t.Run("deve recusar parte do nome de um formato composto", func(t *testing.T) {
		informacoes := informacoesValidas()
		informacoes.NomeFormato = "mp4"
		if erro := limitesTeste.VerificarVideo(informacoes); !errors.Is(erro, ErroFormatoNaoPermitido) {
			t.Fatalf("esperava ErroFormatoNaoPermitido, recebeu %v", erro)
		}
	})

	t.Run("deve tratar como ilegivel um arquivo sem fluxo de video, como um audio em mp4", func(t *testing.T) {
		informacoes := informacoesValidas()
		informacoes.PossuiFluxoVideo = false
		if erro := limitesTeste.VerificarVideo(informacoes); !errors.Is(erro, ErroVideoIlegivel) {
			t.Fatalf("esperava ErroVideoIlegivel, recebeu %v", erro)
		}
	})

	t.Run("deve aceitar o video com exatamente a duracao maxima (RL14)", func(t *testing.T) {
		informacoes := informacoesValidas()
		informacoes.Duracao = 10 * time.Minute
		if erro := limitesTeste.VerificarVideo(informacoes); erro != nil {
			t.Fatalf("esperava aceitar, recebeu %v", erro)
		}
	})

	t.Run("deve aceitar o video de 10 min que mede alguns milissegundos a mais e rende 600 frames (RL14)", func(t *testing.T) {
		informacoes := informacoesValidas()
		informacoes.Duracao = 10*time.Minute + 499*time.Millisecond
		if erro := limitesTeste.VerificarVideo(informacoes); erro != nil {
			t.Fatalf("esperava aceitar, recebeu %v", erro)
		}
	})

	t.Run("deve recusar o video que renderia um frame alem do maximo (RL14)", func(t *testing.T) {
		informacoes := informacoesValidas()
		informacoes.Duracao = 10*time.Minute + 500*time.Millisecond
		if erro := limitesTeste.VerificarVideo(informacoes); !errors.Is(erro, ErroDuracaoExcedida) {
			t.Fatalf("esperava ErroDuracaoExcedida, recebeu %v", erro)
		}
	})

	t.Run("deve aceitar o video sem duracao conhecida, que e conferido depois pelos frames", func(t *testing.T) {
		informacoes := informacoesValidas()
		informacoes.Duracao, informacoes.DuracaoConhecida = time.Hour, false
		if erro := limitesTeste.VerificarVideo(informacoes); erro != nil {
			t.Fatalf("esperava aceitar, recebeu %v", erro)
		}
	})
}

func TestVerificarQuantidadeFrames(t *testing.T) {
	t.Run("deve calcular o maximo de 600 frames para 10 minutos a 1 frame por segundo", func(t *testing.T) {
		if maximo := limitesTeste.QuantidadeMaximaFrames(); maximo != 600 {
			t.Fatalf("esperava 600, recebeu %d", maximo)
		}
	})

	t.Run("deve aceitar de 1 ate o maximo de frames", func(t *testing.T) {
		for _, quantidade := range []int{1, 600} {
			if erro := limitesTeste.VerificarQuantidadeFrames(quantidade); erro != nil {
				t.Errorf("%d frames deviam ser aceitos: %v", quantidade, erro)
			}
		}
	})

	t.Run("deve tratar como ilegivel o video do qual nenhum frame saiu", func(t *testing.T) {
		if erro := limitesTeste.VerificarQuantidadeFrames(0); !errors.Is(erro, ErroVideoIlegivel) {
			t.Fatalf("esperava ErroVideoIlegivel, recebeu %v", erro)
		}
	})

	t.Run("deve recusar por duracao o video que gerou frames alem do maximo", func(t *testing.T) {
		if erro := limitesTeste.VerificarQuantidadeFrames(601); !errors.Is(erro, ErroDuracaoExcedida) {
			t.Fatalf("esperava ErroDuracaoExcedida, recebeu %v", erro)
		}
	})
}

func TestNomeDemultiplexador(t *testing.T) {
	t.Run("deve usar o primeiro nome de um formato composto", func(t *testing.T) {
		casos := map[string]string{"mov,mp4,m4a,3gp,3g2,mj2": "mov", "matroska,webm": "matroska", "avi": "avi"}
		for nomeFormato, esperado := range casos {
			if nome := (InformacoesVideo{NomeFormato: nomeFormato}).NomeDemultiplexador(); nome != esperado {
				t.Errorf("%q: esperava %q, recebeu %q", nomeFormato, esperado, nome)
			}
		}
	})
}

func TestMontarChaveObjetoZip(t *testing.T) {
	t.Run("deve montar a chave fixa do zip do video, igual ao contrato", func(t *testing.T) {
		identificador := uuid.MustParse("0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f")
		if chave := MontarChaveObjetoZip(identificador); chave != "zips/0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f.zip" {
			t.Fatalf("chave inesperada: %s", chave)
		}
	})
}
