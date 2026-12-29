package casosdeuso

import (
	"context"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

// LinkDownload leva o token que autoriza baixar o zip de um unico video ate ExpiraEm.
type LinkDownload struct {
	Token    string
	ExpiraEm time.Time
}

// GerarLinkDownload so libera o link do dono de um video CONCLUIDO com o zip ainda guardado
// (RF03, ADR 0009). Um video de outro usuario responde como inexistente (ADR 0016).
type GerarLinkDownload struct {
	repositorio RepositorioVideos
	assinador   AssinadorLinkDownload
	validade    time.Duration
	obterAgora  func() time.Time
}

func NovoGerarLinkDownload(repositorio RepositorioVideos, assinador AssinadorLinkDownload, validade time.Duration, obterAgora func() time.Time) *GerarLinkDownload {
	return &GerarLinkDownload{repositorio: repositorio, assinador: assinador, validade: validade, obterAgora: obterAgora}
}

func (casoDeUso *GerarLinkDownload) Executar(contexto context.Context, identificadorUsuario uuid.UUID, identificadorVideo uuid.UUID) (LinkDownload, error) {
	video, erro := casoDeUso.repositorio.BuscarPorIdentificador(contexto, identificadorVideo)
	if erro != nil {
		return LinkDownload{}, erro
	}
	if video.Dono.IdentificadorUsuario != identificadorUsuario {
		return LinkDownload{}, dominio.ErroVideoNaoEncontrado
	}
	if erro := video.VerificarDownloadDisponivel(); erro != nil {
		return LinkDownload{}, erro
	}
	// Truncado no segundo: o token leva a expiracao em segundos, e a resposta deve bater com ele.
	expiraEm := casoDeUso.obterAgora().UTC().Add(casoDeUso.validade).Truncate(time.Second)
	return LinkDownload{Token: casoDeUso.assinador.Assinar(video.Identificador, expiraEm), ExpiraEm: expiraEm}, nil
}
