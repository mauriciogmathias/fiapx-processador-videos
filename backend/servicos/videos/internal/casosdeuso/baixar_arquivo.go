package casosdeuso

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

// ArquivoDownload e o zip pronto para transmitir; quem o recebe precisa fechar o conteudo.
type ArquivoDownload struct {
	NomeArquivo string
	Conteudo    ObjetoAberto
}

// BaixarArquivo atende o link temporario: a autorizacao vem so do token de download, que vale
// para um unico video (ADR 0009). O zip e lido do armazenamento em streaming.
type BaixarArquivo struct {
	repositorio   RepositorioVideos
	armazenamento ArmazenamentoObjetos
	assinador     AssinadorLinkDownload
	obterAgora    func() time.Time
}

func NovoBaixarArquivo(repositorio RepositorioVideos, armazenamento ArmazenamentoObjetos, assinador AssinadorLinkDownload, obterAgora func() time.Time) *BaixarArquivo {
	return &BaixarArquivo{repositorio: repositorio, armazenamento: armazenamento, assinador: assinador, obterAgora: obterAgora}
}

func (casoDeUso *BaixarArquivo) Executar(contexto context.Context, identificadorVideo uuid.UUID, token string) (ArquivoDownload, error) {
	if erro := casoDeUso.assinador.Verificar(identificadorVideo, token, casoDeUso.obterAgora().UTC()); erro != nil {
		return ArquivoDownload{}, erro
	}
	video, erro := casoDeUso.repositorio.BuscarPorIdentificador(contexto, identificadorVideo)
	// O contrato da rota nao tem 404: um link assinado para um video que nao existe e invalido.
	if errors.Is(erro, dominio.ErroVideoNaoEncontrado) {
		return ArquivoDownload{}, ErroLinkInvalido
	}
	if erro != nil {
		return ArquivoDownload{}, erro
	}
	if erro := video.VerificarDownloadDisponivel(); erro != nil {
		return ArquivoDownload{}, erro
	}
	objeto, erro := casoDeUso.armazenamento.AbrirObjeto(contexto, video.ChaveObjetoZip)
	// A retencao pode apagar o zip entre a geracao do link e o download.
	if errors.Is(erro, ErroObjetoInexistente) {
		return ArquivoDownload{}, dominio.ErroArquivoExpirado
	}
	if erro != nil {
		return ArquivoDownload{}, erro
	}
	return ArquivoDownload{NomeArquivo: video.NomeArquivoDownload(), Conteudo: objeto}, nil
}
