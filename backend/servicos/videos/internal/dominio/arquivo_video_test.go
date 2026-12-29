package dominio

import (
	"errors"
	"strings"
	"testing"
	"uuid"
)

func TestExtrairExtensaoAceita(t *testing.T) {
	casos := []struct {
		nome             string
		nomeArquivo      string
		extensaoEsperada string
	}{
		{"deve aceitar a extensao em minusculas", "aula-01.mp4", ".mp4"},
		{"deve aceitar a extensao em maiusculas e devolve-la em minusculas", "AULA.MKV", ".mkv"},
		{"deve olhar so a ultima extensao", "aula.final.webm", ".webm"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			extensao, erro := ExtrairExtensaoAceita(caso.nomeArquivo)
			if erro != nil || extensao != caso.extensaoEsperada {
				t.Fatalf("extensao=%q erro=%v", extensao, erro)
			}
		})
	}

	for _, nomeRecusado := range []string{"documento.pdf", "sem_extensao", "video.mp4.exe", ""} {
		t.Run("deve recusar "+nomeRecusado, func(t *testing.T) {
			if _, erro := ExtrairExtensaoAceita(nomeRecusado); !errors.Is(erro, ErroFormatoNaoAceito) {
				t.Fatalf("esperava ErroFormatoNaoAceito, recebeu %v", erro)
			}
		})
	}

	t.Run("deve ter uma assinatura para cada extensao aceita, e so para elas", func(t *testing.T) {
		if len(ExtensoesAceitas) != len(assinaturasPorExtensao) {
			t.Fatalf("%d extensoes e %d assinaturas", len(ExtensoesAceitas), len(assinaturasPorExtensao))
		}
		for _, extensao := range ExtensoesAceitas {
			if _, existe := assinaturasPorExtensao[extensao]; !existe {
				t.Fatalf("sem assinatura para %s", extensao)
			}
		}
	})
}

// Cabecalhos reais de cada formato (os primeiros bytes de arquivos gerados pelo ffmpeg).
var cabecalhosValidos = map[string][]byte{
	".mp4":  []byte("\x00\x00\x00\x20ftypisom\x00\x00\x02\x00"),
	".mov":  []byte("\x00\x00\x00\x14ftypqt  \x00\x00\x00\x00"),
	".avi":  []byte("RIFF\x24\x10\x00\x00AVI LIST"),
	".mkv":  []byte("\x1A\x45\xDF\xA3\x9F\x42\x86\x81\x01\x42\xF7\x81\x01\x42\xF2\x81"),
	".webm": []byte("\x1A\x45\xDF\xA3\x9F\x42\x86\x81\x01\x42\xF7\x81\x01\x42\xF2\x81"),
	".wmv":  {0x30, 0x26, 0xB2, 0x75, 0x8E, 0x66, 0xCF, 0x11, 0xA6, 0xD9, 0x00, 0xAA, 0x00, 0x62, 0xCE, 0x6C},
	".flv":  []byte("FLV\x01\x05\x00\x00\x00\x09\x00\x00\x00\x00\x12\x00\x00"),
}

func TestValidarAssinatura(t *testing.T) {
	for extensao, cabecalho := range cabecalhosValidos {
		t.Run("deve aceitar o cabecalho real de "+extensao, func(t *testing.T) {
			if erro := ValidarAssinatura(extensao, cabecalho); erro != nil {
				t.Fatalf("recusou: %v", erro)
			}
		})
	}

	t.Run("deve aceitar um QuickTime antigo que comeca pela caixa moov", func(t *testing.T) {
		if erro := ValidarAssinatura(".mov", []byte("\x00\x00\x10\x00moov\x00\x00\x00\x6Cmvhd")); erro != nil {
			t.Fatalf("recusou: %v", erro)
		}
	})

	casosRecusados := []struct {
		nome      string
		extensao  string
		cabecalho []byte
	}{
		{"deve recusar um PDF renomeado para .mp4", ".mp4", []byte("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n12")},
		{"deve recusar um MKV renomeado para .mp4", ".mp4", cabecalhosValidos[".mkv"]},
		{"deve recusar um WAV, que tambem e RIFF, como .avi", ".avi", []byte("RIFF\x24\x10\x00\x00WAVEfmt ")},
		{"deve recusar arquivo vazio", ".mp4", nil},
		{"deve recusar arquivo menor que a assinatura", ".avi", []byte("RIFF\x24")},
		{"deve recusar extensao nao aceita mesmo com cabecalho valido", ".exe", cabecalhosValidos[".mp4"]},
	}
	for _, caso := range casosRecusados {
		t.Run(caso.nome, func(t *testing.T) {
			if erro := ValidarAssinatura(caso.extensao, caso.cabecalho); !errors.Is(erro, ErroConteudoInesperado) {
				t.Fatalf("esperava ErroConteudoInesperado, recebeu %v", erro)
			}
		})
	}
}

func TestMontarChaveObjetoVideo(t *testing.T) {
	t.Run("deve usar so o identificador e a extensao, nunca o nome enviado", func(t *testing.T) {
		identificador := uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30")
		if chave := MontarChaveObjetoVideo(identificador, ".mp4"); chave != "videos/0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30.mp4" {
			t.Fatalf("chave inesperada: %s", chave)
		}
	})
}

func TestLimparNomeArquivo(t *testing.T) {
	casos := []struct {
		nome         string
		nomeArquivo  string
		nomeEsperado string
	}{
		{"deve manter um nome comum com acentos", "Aula de revisão.mp4", "Aula de revisão.mp4"},
		{"deve tirar caracteres de controle", "aula\r\n\x00-01.mp4", "aula-01.mp4"},
		{"deve tirar espacos das pontas", "  aula.mp4  ", "aula.mp4"},
		{"deve tirar bytes que nao sao UTF-8", "aula\xff.mp4", "aula.mp4"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			if nomeLimpo := LimparNomeArquivo(caso.nomeArquivo); nomeLimpo != caso.nomeEsperado {
				t.Fatalf("esperava %q, recebeu %q", caso.nomeEsperado, nomeLimpo)
			}
		})
	}

	t.Run("deve limitar o tamanho contando caracteres, sem cortar um acento ao meio", func(t *testing.T) {
		nomeLimpo := LimparNomeArquivo(strings.Repeat("ç", TamanhoMaximoNomeArquivo+10))
		if len([]rune(nomeLimpo)) != TamanhoMaximoNomeArquivo || strings.ContainsRune(nomeLimpo, '\uFFFD') {
			t.Fatalf("nome limitado inesperado: %d caracteres", len([]rune(nomeLimpo)))
		}
	})
}

func TestExtrairIdentificadorDaChaveVideo(t *testing.T) {
	identificador := uuid.MustParse("0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30")

	t.Run("deve recuperar o identificador da chave montada pelo servico", func(t *testing.T) {
		obtido, valido := ExtrairIdentificadorDaChaveVideo(MontarChaveObjetoVideo(identificador, ".webm"))
		if !valido || obtido != identificador {
			t.Fatalf("esperava %s, recebeu %s valido=%v", identificador, obtido, valido)
		}
	})

	for _, chave := range []string{"zips/" + identificador.String() + ".zip", "videos/nao-e-uuid.mp4", "outro/" + identificador.String() + ".mp4", "videos/"} {
		t.Run("deve recusar a chave fora do formato "+chave, func(t *testing.T) {
			if _, valido := ExtrairIdentificadorDaChaveVideo(chave); valido {
				t.Fatalf("nao esperava chave valida: %s", chave)
			}
		})
	}
}
