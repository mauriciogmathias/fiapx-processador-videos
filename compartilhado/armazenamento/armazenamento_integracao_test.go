package armazenamento

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/minio/minio-go/v7"
)

const (
	variavelEnderecoTestes = "ENDERECO_ARMAZENAMENTO_TESTES"
	bucketTestes           = "fiapx-arquivos"
	// Maior que uma parte, para o envio sem tamanho conhecido passar pelo caminho em partes.
	tamanhoArquivoGrandeBytes = tamanhoParteEnvioBytes + 3<<20
)

func conectarArmazenamentoTestes(t *testing.T) *Armazenamento {
	t.Helper()
	endereco := os.Getenv(variavelEnderecoTestes)
	if endereco == "" {
		t.Skipf("defina %s (e as chaves do .env) para rodar os testes de integracao", variavelEnderecoTestes)
	}
	armazenamento, erro := Conectar(context.Background(), Configuracao{
		Endereco:     endereco,
		ChaveAcesso:  os.Getenv("CHAVE_ACESSO_ARMAZENAMENTO"),
		ChaveSecreta: os.Getenv("CHAVE_SECRETA_ARMAZENAMENTO"),
		Bucket:       bucketTestes,
	})
	if erro != nil {
		t.Fatalf("conectar: %v", erro)
	}
	return armazenamento
}

func gerarChaveTeste(t *testing.T) string {
	t.Helper()
	sufixo := make([]byte, 6)
	if _, erro := rand.Read(sufixo); erro != nil {
		t.Fatalf("gerar sufixo: %v", erro)
	}
	return "testes/" + hex.EncodeToString(sufixo) + ".bin"
}

func lerObjeto(t *testing.T, armazenamento *Armazenamento, chave string) ([]byte, error) {
	t.Helper()
	objeto, erro := armazenamento.cliente.GetObject(context.Background(), armazenamento.bucket, chave, minio.GetObjectOptions{})
	if erro != nil {
		return nil, erro
	}
	defer func() {
		if erro := objeto.Close(); erro != nil {
			t.Errorf("fechar objeto: %v", erro)
		}
	}()
	return io.ReadAll(objeto)
}

func apagarAoFinal(t *testing.T, armazenamento *Armazenamento, chave string) {
	t.Cleanup(func() {
		if erro := armazenamento.ApagarObjeto(context.Background(), chave); erro != nil {
			t.Errorf("apagar %s: %v", chave, erro)
		}
	})
}

func TestArmazenamento(t *testing.T) {
	armazenamento := conectarArmazenamentoTestes(t)
	contexto := context.Background()

	t.Run("deve gravar em partes um arquivo maior que uma parte, sem saber o tamanho antes", func(t *testing.T) {
		chave := gerarChaveTeste(t)
		apagarAoFinal(t, armazenamento, chave)
		conteudo := make([]byte, tamanhoArquivoGrandeBytes)
		if _, erro := rand.Read(conteudo); erro != nil {
			t.Fatalf("gerar conteudo: %v", erro)
		}
		// io.MultiReader esconde o tamanho, como o corpo de um envio multipart.
		tamanhoGravado, erro := armazenamento.GravarObjeto(contexto, chave, io.MultiReader(bytes.NewReader(conteudo)))
		if erro != nil || tamanhoGravado != tamanhoArquivoGrandeBytes {
			t.Fatalf("tamanho=%d erro=%v", tamanhoGravado, erro)
		}
		conteudoLido, erro := lerObjeto(t, armazenamento, chave)
		if erro != nil || sha256.Sum256(conteudoLido) != sha256.Sum256(conteudo) {
			t.Fatalf("o conteudo lido nao e o gravado: %v", erro)
		}
	})

	t.Run("nao deve deixar objeto gravado quando a leitura do conteudo falha no meio", func(t *testing.T) {
		chave := gerarChaveTeste(t)
		conteudoComFalha := io.MultiReader(bytes.NewReader(make([]byte, tamanhoArquivoGrandeBytes)), leitorComFalha{})
		if _, erro := armazenamento.GravarObjeto(contexto, chave, conteudoComFalha); erro == nil {
			t.Fatal("esperava a falha da leitura")
		}
		if _, erro := armazenamento.cliente.StatObject(contexto, armazenamento.bucket, chave, minio.StatObjectOptions{}); minio.ToErrorResponse(erro).Code != minio.NoSuchKey {
			t.Fatalf("o objeto nao devia existir: %v", erro)
		}
	})

	t.Run("deve apagar o objeto e aceitar apagar de novo o que ja nao existe", func(t *testing.T) {
		chave := gerarChaveTeste(t)
		if _, erro := armazenamento.GravarObjeto(contexto, chave, bytes.NewReader([]byte("pequeno"))); erro != nil {
			t.Fatalf("gravar: %v", erro)
		}
		for range 2 {
			if erro := armazenamento.ApagarObjeto(contexto, chave); erro != nil {
				t.Fatalf("apagar: %v", erro)
			}
		}
		if _, erro := lerObjeto(t, armazenamento, chave); minio.ToErrorResponse(erro).Code != minio.NoSuchKey {
			t.Fatalf("esperava NoSuchKey, recebeu %v", erro)
		}
	})

	t.Run("deve recusar na subida um bucket que nao existe", func(t *testing.T) {
		_, erro := Conectar(contexto, Configuracao{
			Endereco:     os.Getenv(variavelEnderecoTestes),
			ChaveAcesso:  os.Getenv("CHAVE_ACESSO_ARMAZENAMENTO"),
			ChaveSecreta: os.Getenv("CHAVE_SECRETA_ARMAZENAMENTO"),
			Bucket:       "bucket-que-nao-existe",
		})
		if erro == nil {
			t.Fatal("esperava erro para bucket inexistente")
		}
	})

	t.Run("deve recusar na subida uma credencial errada", func(t *testing.T) {
		_, erro := Conectar(contexto, Configuracao{
			Endereco: os.Getenv(variavelEnderecoTestes), ChaveAcesso: "errada", ChaveSecreta: "errada", Bucket: bucketTestes,
		})
		if erro == nil {
			t.Fatal("esperava erro para credencial errada")
		}
	})
}

type leitorComFalha struct{}

func (leitorComFalha) Read(destino []byte) (int, error) {
	return 0, errors.New("conexao interrompida")
}
