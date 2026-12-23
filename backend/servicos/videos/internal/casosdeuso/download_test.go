package casosdeuso

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const validadeLinkTeste = 5 * time.Minute

var conteudoZipTeste = []byte("zip com os frames")

type cenarioDownload struct {
	repositorio   *repositorioVideosEmMemoria
	armazenamento *armazenamentoEmMemoria
	video         dominio.Video
	gerarLink     *GerarLinkDownload
	baixar        *BaixarArquivo
}

// novoCenarioDownload guarda um video no status pedido; o concluido ja tem o zip no armazenamento.
func novoCenarioDownload(t *testing.T, status dominio.Status, obterAgoraNoDownload func() time.Time) cenarioDownload {
	t.Helper()
	repositorio := novoRepositorioVideosEmMemoria()
	armazenamento := novoArmazenamentoEmMemoria()
	video := dominio.NovoVideoRecebido(uuid.NewV7(), donoEnvio, "aula 01.mp4", 1024, "videos/x.mp4", momentoFixo)
	switch status {
	case dominio.StatusConcluido:
		if _, erro := video.MarcarConcluido("zips/x.zip", 245, momentoFixo); erro != nil {
			t.Fatal(erro)
		}
		armazenamento.objetos[video.ChaveObjetoZip] = conteudoZipTeste
	case dominio.StatusErro:
		if _, erro := video.MarcarErro(dominio.MotivoVideoIlegivel, momentoFixo); erro != nil {
			t.Fatal(erro)
		}
	}
	repositorio.videos[video.Identificador] = video
	return cenarioDownload{
		repositorio:   repositorio,
		armazenamento: armazenamento,
		video:         video,
		gerarLink:     NovoGerarLinkDownload(repositorio, assinadorEmMemoria{}, validadeLinkTeste, obterMomentoFixo),
		baixar:        NovoBaixarArquivo(repositorio, armazenamento, assinadorEmMemoria{}, obterAgoraNoDownload),
	}
}

func (cenario cenarioDownload) expirarArquivos() {
	video := cenario.repositorio.videos[cenario.video.Identificador]
	video.MarcarArquivosExpirados(momentoFixo)
	cenario.repositorio.videos[cenario.video.Identificador] = video
}

func TestGerarLinkDownload(t *testing.T) {
	contexto := context.Background()

	t.Run("deve gerar o link do dono de um video concluido, valido pelo prazo configurado", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		link, erro := cenario.gerarLink.Executar(contexto, donoEnvio.IdentificadorUsuario, cenario.video.Identificador)
		if erro != nil || !link.ExpiraEm.Equal(momentoFixo.Add(validadeLinkTeste)) || link.Token != (assinadorEmMemoria{}).Assinar(cenario.video.Identificador, link.ExpiraEm) {
			t.Fatalf("link=%+v erro=%v", link, erro)
		}
	})

	t.Run("deve responder como inexistente o video de outro usuario", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		if _, erro := cenario.gerarLink.Executar(contexto, uuid.NewV7(), cenario.video.Identificador); !errors.Is(erro, dominio.ErroVideoNaoEncontrado) {
			t.Fatalf("esperava ErroVideoNaoEncontrado, recebeu %v", erro)
		}
	})

	t.Run("deve recusar o video que nao existe", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		if _, erro := cenario.gerarLink.Executar(contexto, donoEnvio.IdentificadorUsuario, uuid.NewV7()); !errors.Is(erro, dominio.ErroVideoNaoEncontrado) {
			t.Fatalf("esperava ErroVideoNaoEncontrado, recebeu %v", erro)
		}
	})

	t.Run("deve recusar o video que nao esta concluido", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusErro, obterMomentoFixo)
		if _, erro := cenario.gerarLink.Executar(contexto, donoEnvio.IdentificadorUsuario, cenario.video.Identificador); !errors.Is(erro, dominio.ErroVideoNaoConcluido) {
			t.Fatalf("esperava ErroVideoNaoConcluido, recebeu %v", erro)
		}
	})

	t.Run("deve recusar o video cujo zip expirou", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		cenario.expirarArquivos()
		if _, erro := cenario.gerarLink.Executar(contexto, donoEnvio.IdentificadorUsuario, cenario.video.Identificador); !errors.Is(erro, dominio.ErroArquivoExpirado) {
			t.Fatalf("esperava ErroArquivoExpirado, recebeu %v", erro)
		}
	})
}

func TestBaixarArquivo(t *testing.T) {
	contexto := context.Background()
	gerarToken := func(t *testing.T, cenario cenarioDownload) string {
		t.Helper()
		link, erro := cenario.gerarLink.Executar(contexto, donoEnvio.IdentificadorUsuario, cenario.video.Identificador)
		if erro != nil {
			t.Fatalf("gerar link: %v", erro)
		}
		return link.Token
	}

	t.Run("deve entregar o zip com o nome do video e o tamanho", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		arquivo, erro := cenario.baixar.Executar(contexto, cenario.video.Identificador, gerarToken(t, cenario))
		if erro != nil {
			t.Fatalf("baixar: %v", erro)
		}
		conteudo, erro := io.ReadAll(arquivo.Conteudo.Conteudo)
		if erro != nil || string(conteudo) != string(conteudoZipTeste) || arquivo.Conteudo.TamanhoBytes != int64(len(conteudoZipTeste)) || arquivo.NomeArquivo != "aula 01.zip" {
			t.Fatalf("arquivo inesperado: %+v %q %v", arquivo, conteudo, erro)
		}
	})

	t.Run("deve recusar o link de outro video", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		if _, erro := cenario.baixar.Executar(contexto, uuid.NewV7(), gerarToken(t, cenario)); !errors.Is(erro, ErroLinkInvalido) {
			t.Fatalf("esperava ErroLinkInvalido, recebeu %v", erro)
		}
	})

	t.Run("deve recusar o link depois do prazo de validade", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, func() time.Time { return momentoFixo.Add(validadeLinkTeste) })
		if _, erro := cenario.baixar.Executar(contexto, cenario.video.Identificador, gerarToken(t, cenario)); !errors.Is(erro, ErroLinkInvalido) {
			t.Fatalf("esperava ErroLinkInvalido, recebeu %v", erro)
		}
	})

	t.Run("deve recusar como link invalido o link de um video que nao existe", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		token := gerarToken(t, cenario)
		delete(cenario.repositorio.videos, cenario.video.Identificador)
		if _, erro := cenario.baixar.Executar(contexto, cenario.video.Identificador, token); !errors.Is(erro, ErroLinkInvalido) {
			t.Fatalf("esperava ErroLinkInvalido, recebeu %v", erro)
		}
	})

	t.Run("deve devolver a falha do banco ao buscar o video", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		token := gerarToken(t, cenario)
		erroBanco := errors.New("banco fora do ar")
		cenario.repositorio.erroBusca = erroBanco
		if _, erro := cenario.baixar.Executar(contexto, cenario.video.Identificador, token); !errors.Is(erro, erroBanco) {
			t.Fatalf("esperava a falha do banco, recebeu %v", erro)
		}
	})

	t.Run("deve responder expirado quando a retencao ja registrou a expiracao", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		token := gerarToken(t, cenario)
		cenario.expirarArquivos()
		if _, erro := cenario.baixar.Executar(contexto, cenario.video.Identificador, token); !errors.Is(erro, dominio.ErroArquivoExpirado) {
			t.Fatalf("esperava ErroArquivoExpirado, recebeu %v", erro)
		}
	})

	t.Run("deve responder expirado quando a retencao apagou o zip depois do link", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		token := gerarToken(t, cenario)
		delete(cenario.armazenamento.objetos, cenario.video.ChaveObjetoZip)
		if _, erro := cenario.baixar.Executar(contexto, cenario.video.Identificador, token); !errors.Is(erro, dominio.ErroArquivoExpirado) {
			t.Fatalf("esperava ErroArquivoExpirado, recebeu %v", erro)
		}
	})

	t.Run("deve devolver a falha do armazenamento", func(t *testing.T) {
		cenario := novoCenarioDownload(t, dominio.StatusConcluido, obterMomentoFixo)
		erroArmazenamento := errors.New("armazenamento fora do ar")
		cenario.armazenamento.erroAbertura = erroArmazenamento
		if _, erro := cenario.baixar.Executar(contexto, cenario.video.Identificador, gerarToken(t, cenario)); !errors.Is(erro, erroArmazenamento) {
			t.Fatalf("esperava a falha do armazenamento, recebeu %v", erro)
		}
	})
}
