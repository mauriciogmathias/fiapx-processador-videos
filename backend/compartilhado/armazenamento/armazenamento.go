// Package armazenamento grava, le, lista e apaga objetos no armazenamento S3 (SeaweedFS, ADR
// 0017) com o cliente minio-go, isolado aqui atras de tipos proprios.
package armazenamento

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Sem o tamanho antes do envio, o cliente manda o arquivo em partes; com partes de 16 MB, um
// envio de 500 MB usou no maximo 33 MB de memoria na validacao do ADR 0017.
const tamanhoParteEnvioBytes = 16 << 20

const tipoConteudoBinario = "application/octet-stream"

var ErroObjetoInexistente = errors.New("o objeto nao existe no armazenamento")

type Configuracao struct {
	Endereco     string
	ChaveAcesso  string
	ChaveSecreta string
	Bucket       string
}

type Armazenamento struct {
	cliente *minio.Client
	bucket  string
}

// Conectar confere a credencial e o bucket ja na subida, para o servico nao aceitar envios que
// falhariam depois. So HTTP: o trafego nao sai da rede local (limitacao documentada no ADR 0016).
func Conectar(contexto context.Context, configuracao Configuracao) (*Armazenamento, error) {
	cliente, erro := minio.New(configuracao.Endereco, &minio.Options{
		Creds:  credentials.NewStaticV4(configuracao.ChaveAcesso, configuracao.ChaveSecreta, ""),
		Secure: false,
	})
	if erro != nil {
		return nil, fmt.Errorf("criar o cliente do armazenamento: %w", erro)
	}
	existe, erro := cliente.BucketExists(contexto, configuracao.Bucket)
	if erro != nil {
		return nil, fmt.Errorf("consultar o bucket %s: %w", configuracao.Bucket, erro)
	}
	if !existe {
		return nil, fmt.Errorf("o bucket %s nao existe", configuracao.Bucket)
	}
	return &Armazenamento{cliente: cliente, bucket: configuracao.Bucket}, nil
}

// GravarObjeto envia em streaming, sem conhecer o tamanho antes. Se a leitura do conteudo falhar,
// o envio e abortado e nenhum objeto fica gravado.
func (armazenamento *Armazenamento) GravarObjeto(contexto context.Context, chave string, conteudo io.Reader) (int64, error) {
	informacoes, erro := armazenamento.cliente.PutObject(contexto, armazenamento.bucket, chave, conteudo, -1, minio.PutObjectOptions{
		PartSize:    tamanhoParteEnvioBytes,
		ContentType: tipoConteudoBinario,
	})
	if erro != nil {
		return 0, fmt.Errorf("gravar o objeto %s: %w", chave, erro)
	}
	return informacoes.Size, nil
}

// ApagarObjeto nao falha se o objeto ja nao existe.
func (armazenamento *Armazenamento) ApagarObjeto(contexto context.Context, chave string) error {
	if erro := armazenamento.cliente.RemoveObject(contexto, armazenamento.bucket, chave, minio.RemoveObjectOptions{}); erro != nil {
		return fmt.Errorf("apagar o objeto %s: %w", chave, erro)
	}
	return nil
}

// AbrirObjeto devolve o conteudo para leitura em streaming, que quem chama precisa fechar, e o
// tamanho. Devolve ErroObjetoInexistente se nao ha objeto com a chave.
func (armazenamento *Armazenamento) AbrirObjeto(contexto context.Context, chave string) (io.ReadCloser, int64, error) {
	objeto, erro := armazenamento.cliente.GetObject(contexto, armazenamento.bucket, chave, minio.GetObjectOptions{})
	if erro != nil {
		return nil, 0, traduzirErroLeitura(chave, erro)
	}
	// O GetObject so faz a requisicao na primeira leitura; o Stat a antecipa para o erro aparecer aqui.
	informacoes, erro := objeto.Stat()
	if erro != nil {
		return nil, 0, errors.Join(traduzirErroLeitura(chave, erro), objeto.Close())
	}
	return objeto, informacoes.Size, nil
}

func traduzirErroLeitura(chave string, erro error) error {
	if minio.ToErrorResponse(erro).Code == minio.NoSuchKey {
		return fmt.Errorf("abrir o objeto %s: %w", chave, ErroObjetoInexistente)
	}
	return fmt.Errorf("abrir o objeto %s: %w", chave, erro)
}

// ListarChavesAntigas devolve as chaves do prefixo modificadas antes da data, em todos os niveis
// abaixo dele.
func (armazenamento *Armazenamento) ListarChavesAntigas(contexto context.Context, prefixo string, modificadasAntesDe time.Time) ([]string, error) {
	// Cancelar ao sair encerra a listagem em andamento quando ela para no meio por erro.
	contextoListagem, cancelarListagem := context.WithCancel(contexto)
	defer cancelarListagem()
	var chaves []string
	for objeto := range armazenamento.cliente.ListObjectsIter(contextoListagem, armazenamento.bucket, minio.ListObjectsOptions{Prefix: prefixo, Recursive: true}) {
		if objeto.Err != nil {
			return nil, fmt.Errorf("listar os objetos de %s: %w", prefixo, objeto.Err)
		}
		if objeto.LastModified.Before(modificadasAntesDe) {
			chaves = append(chaves, objeto.Key)
		}
	}
	return chaves, nil
}
