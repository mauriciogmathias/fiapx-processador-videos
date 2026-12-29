package dominio

import (
	"bytes"
	"errors"
	"path"
	"strings"
	"unicode"
	"uuid"
)

// TamanhoCabecalhoAssinatura e quantos bytes do inicio do arquivo bastam para reconhecer todos
// os formatos aceitos (o maior e o GUID de 16 bytes do ASF, usado pelo .wmv).
const TamanhoCabecalhoAssinatura = 16

// TamanhoMaximoNomeArquivo limita o nome guardado so para exibicao.
const TamanhoMaximoNomeArquivo = 255

var (
	ErroFormatoNaoAceito = errors.New("formato de video nao aceito")
	// ErroConteudoInesperado indica um arquivo vazio ou cujo conteudo nao e o da extensao.
	ErroConteudoInesperado = errors.New("o conteudo do arquivo nao e o do formato informado")
	ErroArquivoMuitoGrande = errors.New("arquivo acima do tamanho maximo")
)

// ExtensoesAceitas segue o projeto base (RL07), na ordem usada nas mensagens ao usuario.
var ExtensoesAceitas = []string{".mp4", ".avi", ".mov", ".mkv", ".wmv", ".flv", ".webm"}

// trechoAssinatura e um conteudo esperado numa posicao fixa do inicio do arquivo.
type trechoAssinatura struct {
	posicao  int
	conteudo []byte
}

// assinaturaFormato e aceita quando todos os seus trechos aparecem no cabecalho.
type assinaturaFormato []trechoAssinatura

// Arquivos MP4 e QuickTime comecam com uma caixa: 4 bytes de tamanho e, na posicao 4, o tipo.
// Arquivos QuickTime antigos podem comecar por outra caixa que nao a ftyp.
var assinaturasIsoBmff = []assinaturaFormato{
	{{posicao: 4, conteudo: []byte("ftyp")}},
	{{posicao: 4, conteudo: []byte("moov")}},
	{{posicao: 4, conteudo: []byte("mdat")}},
	{{posicao: 4, conteudo: []byte("wide")}},
	{{posicao: 4, conteudo: []byte("free")}},
	{{posicao: 4, conteudo: []byte("skip")}},
}

// O AVI e um arquivo RIFF: "RIFF", 4 bytes de tamanho e o tipo "AVI " na posicao 8.
var assinaturasAvi = []assinaturaFormato{
	{{posicao: 0, conteudo: []byte("RIFF")}, {posicao: 8, conteudo: []byte("AVI ")}},
}

// MKV e WebM usam o cabecalho EBML; o WMV, o GUID do cabecalho ASF.
var (
	assinaturasMatroska = []assinaturaFormato{{{posicao: 0, conteudo: []byte{0x1A, 0x45, 0xDF, 0xA3}}}}
	assinaturasAsf      = []assinaturaFormato{{{posicao: 0, conteudo: []byte{
		0x30, 0x26, 0xB2, 0x75, 0x8E, 0x66, 0xCF, 0x11, 0xA6, 0xD9, 0x00, 0xAA, 0x00, 0x62, 0xCE, 0x6C,
	}}}}
	assinaturasFlv = []assinaturaFormato{{{posicao: 0, conteudo: []byte("FLV")}}}
)

// assinaturasPorExtensao confere o inicio do arquivo, para nao aceitar so pela extensao (corrige
// o projeto base). A validacao completa, com o ffprobe, e do processador.
var assinaturasPorExtensao = map[string][]assinaturaFormato{
	".mp4":  assinaturasIsoBmff,
	".mov":  assinaturasIsoBmff,
	".avi":  assinaturasAvi,
	".mkv":  assinaturasMatroska,
	".webm": assinaturasMatroska,
	".wmv":  assinaturasAsf,
	".flv":  assinaturasFlv,
}

// ExtrairExtensaoAceita devolve a extensao em minusculas, ou ErroFormatoNaoAceito.
func ExtrairExtensaoAceita(nomeArquivo string) (string, error) {
	extensao := strings.ToLower(path.Ext(nomeArquivo))
	if _, aceita := assinaturasPorExtensao[extensao]; !aceita {
		return "", ErroFormatoNaoAceito
	}
	return extensao, nil
}

// ValidarAssinatura confere se o inicio do arquivo combina com a extensao informada.
func ValidarAssinatura(extensao string, cabecalho []byte) error {
	for _, assinatura := range assinaturasPorExtensao[extensao] {
		if assinatura.combinaCom(cabecalho) {
			return nil
		}
	}
	return ErroConteudoInesperado
}

// ExtrairIdentificadorDaChaveVideo faz o caminho inverso de MontarChaveObjetoVideo, para a
// limpeza encontrar objetos sem video no banco. Uma chave fora do formato nunca e do servico.
func ExtrairIdentificadorDaChaveVideo(chave string) (uuid.UUID, bool) {
	nomeObjeto, temPrefixo := strings.CutPrefix(chave, PrefixoObjetosVideo)
	if !temPrefixo {
		return uuid.UUID{}, false
	}
	identificador, erro := uuid.Parse(strings.TrimSuffix(nomeObjeto, path.Ext(nomeObjeto)))
	return identificador, erro == nil
}

// PrefixoObjetosVideo agrupa os videos enviados no armazenamento (docs/contratos/modelo-de-dados.md).
const PrefixoObjetosVideo = "videos/"

// MontarChaveObjetoVideo usa so o identificador e a extensao: o nome enviado nunca vira caminho
// (ADR 0016).
func MontarChaveObjetoVideo(identificador uuid.UUID, extensao string) string {
	return PrefixoObjetosVideo + identificador.String() + extensao
}

// LimparNomeArquivo tira caracteres de controle e espacos das pontas e limita o tamanho; o nome
// serve so para exibicao.
func LimparNomeArquivo(nomeArquivo string) string {
	semControle := strings.Map(func(caractere rune) rune {
		if unicode.IsControl(caractere) {
			return -1
		}
		return caractere
	}, strings.ToValidUTF8(nomeArquivo, ""))
	runas := []rune(strings.TrimSpace(semControle))
	if len(runas) > TamanhoMaximoNomeArquivo {
		runas = runas[:TamanhoMaximoNomeArquivo]
	}
	return string(runas)
}

func (assinatura assinaturaFormato) combinaCom(cabecalho []byte) bool {
	for _, trecho := range assinatura {
		fimTrecho := trecho.posicao + len(trecho.conteudo)
		if len(cabecalho) < fimTrecho || !bytes.Equal(cabecalho[trecho.posicao:fimTrecho], trecho.conteudo) {
			return false
		}
	}
	return true
}
