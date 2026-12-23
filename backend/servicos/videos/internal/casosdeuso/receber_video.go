package casosdeuso

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

// Se o registro no banco falhar depois do envio, o objeto e apagado mesmo com o pedido ja
// cancelado; o limite evita que essa limpeza prenda a resposta.
const tempoMaximoLimpezaObjeto = 10 * time.Second

type PedidoEnvio struct {
	Dono        dominio.Dono
	NomeArquivo string
	Conteudo    io.Reader
}

// ReceberVideo grava o video no armazenamento em streaming e registra o video com o pedido de
// processamento na outbox, na mesma transacao: so depois disso o envio e confirmado (RF05).
type ReceberVideo struct {
	repositorio        RepositorioVideos
	armazenamento      ArmazenamentoObjetos
	tamanhoMaximoBytes int64
	obterAgora         func() time.Time
}

func NovoReceberVideo(repositorio RepositorioVideos, armazenamento ArmazenamentoObjetos, tamanhoMaximoBytes int64, obterAgora func() time.Time) *ReceberVideo {
	return &ReceberVideo{repositorio: repositorio, armazenamento: armazenamento, tamanhoMaximoBytes: tamanhoMaximoBytes, obterAgora: obterAgora}
}

func (casoDeUso *ReceberVideo) Executar(contexto context.Context, pedido PedidoEnvio) (dominio.Video, error) {
	nomeArquivo := dominio.LimparNomeArquivo(pedido.NomeArquivo)
	extensao, erro := dominio.ExtrairExtensaoAceita(nomeArquivo)
	if erro != nil {
		return dominio.Video{}, erro
	}
	cabecalho, erro := lerCabecalho(pedido.Conteudo)
	if erro != nil {
		return dominio.Video{}, erro
	}
	if erro := dominio.ValidarAssinatura(extensao, cabecalho); erro != nil {
		return dominio.Video{}, erro
	}

	identificador := uuid.NewV7()
	chaveObjeto := dominio.MontarChaveObjetoVideo(identificador, extensao)
	tamanhoBytes, erro := casoDeUso.gravarVideo(contexto, chaveObjeto, io.MultiReader(bytes.NewReader(cabecalho), pedido.Conteudo))
	if erro != nil {
		return dominio.Video{}, erro
	}

	agora := casoDeUso.obterAgora().UTC()
	video := dominio.NovoVideoRecebido(identificador, pedido.Dono, nomeArquivo, tamanhoBytes, chaveObjeto, agora)
	evento, erro := novoEventoSaida(eventos.TipoVideoEnviado, eventos.VideoEnviado{IdentificadorVideo: identificador, ChaveObjetoVideo: chaveObjeto}, agora)
	if erro != nil {
		return dominio.Video{}, errors.Join(erro, casoDeUso.apagarObjetoGravado(contexto, chaveObjeto))
	}
	if erro := casoDeUso.repositorio.RegistrarRecebido(contexto, video, evento); erro != nil {
		return dominio.Video{}, errors.Join(fmt.Errorf("registrar o video: %w", erro), casoDeUso.apagarObjetoGravado(contexto, chaveObjeto))
	}
	return video, nil
}

// lerCabecalho le o inicio do arquivo; um arquivo menor que o cabecalho vem inteiro, e a
// validacao da assinatura o recusa.
func lerCabecalho(conteudo io.Reader) ([]byte, error) {
	cabecalho := make([]byte, dominio.TamanhoCabecalhoAssinatura)
	lidos, erro := io.ReadFull(conteudo, cabecalho)
	if erro != nil && !errors.Is(erro, io.EOF) && !errors.Is(erro, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("ler o inicio do arquivo: %w", erro)
	}
	return cabecalho[:lidos], nil
}

func (casoDeUso *ReceberVideo) gravarVideo(contexto context.Context, chaveObjeto string, conteudo io.Reader) (int64, error) {
	conteudoLimitado := &leitorLimitado{leitor: conteudo, bytesRestantes: casoDeUso.tamanhoMaximoBytes}
	tamanhoBytes, erro := casoDeUso.armazenamento.GravarObjeto(contexto, chaveObjeto, conteudoLimitado)
	if conteudoLimitado.excedeuLimite {
		return 0, dominio.ErroArquivoMuitoGrande
	}
	if erro != nil {
		return 0, fmt.Errorf("gravar o video no armazenamento: %w", erro)
	}
	return tamanhoBytes, nil
}

// Se a limpeza tambem falhar, o objeto fica orfao e a rotina de retencao o apaga (DP09).
func (casoDeUso *ReceberVideo) apagarObjetoGravado(contexto context.Context, chaveObjeto string) error {
	contextoLimpeza, cancelar := context.WithTimeout(context.WithoutCancel(contexto), tempoMaximoLimpezaObjeto)
	defer cancelar()
	if erro := casoDeUso.armazenamento.ApagarObjeto(contextoLimpeza, chaveObjeto); erro != nil {
		return fmt.Errorf("apagar o video sem registro: %w", erro)
	}
	return nil
}
