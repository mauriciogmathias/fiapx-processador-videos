package casosdeuso

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/compartilhado/eventos"
	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

const tamanhoMaximoTeste = 64

var (
	cabecalhoMp4 = []byte("\x00\x00\x00\x20ftypisom\x00\x00\x02\x00")
	donoEnvio    = dominio.Dono{IdentificadorUsuario: uuid.MustParse("0193f0d2-0000-7000-8000-000000000001"), NomeUsuario: "maria.silva", Email: "maria@exemplo.com"}
)

func conteudoMp4ComTamanho(tamanhoBytes int) []byte {
	return append(bytes.Clone(cabecalhoMp4), bytes.Repeat([]byte{0x42}, tamanhoBytes-len(cabecalhoMp4))...)
}

type cenarioEnvio struct {
	repositorio   *repositorioVideosEmMemoria
	armazenamento *armazenamentoEmMemoria
	receberVideo  *ReceberVideo
}

func novoCenarioEnvio() cenarioEnvio {
	repositorio := novoRepositorioVideosEmMemoria()
	armazenamento := novoArmazenamentoEmMemoria()
	return cenarioEnvio{
		repositorio:   repositorio,
		armazenamento: armazenamento,
		receberVideo:  NovoReceberVideo(repositorio, armazenamento, tamanhoMaximoTeste, obterMomentoFixo),
	}
}

func (cenario cenarioEnvio) enviar(nomeArquivo string, conteudo io.Reader) (dominio.Video, error) {
	return cenario.receberVideo.Executar(context.Background(), PedidoEnvio{Dono: donoEnvio, NomeArquivo: nomeArquivo, Conteudo: conteudo})
}

func TestReceberVideo(t *testing.T) {
	t.Run("deve gravar o video e registra-lo com o pedido de processamento na outbox", func(t *testing.T) {
		cenario := novoCenarioEnvio()
		conteudo := conteudoMp4ComTamanho(40)
		video, erro := cenario.enviar(" Aula 01.MP4 ", bytes.NewReader(conteudo))
		if erro != nil {
			t.Fatalf("enviar: %v", erro)
		}
		chaveEsperada := "videos/" + video.Identificador.String() + ".mp4"
		if video.Status != dominio.StatusRecebido || video.Dono != donoEnvio || video.NomeArquivo != "Aula 01.MP4" ||
			video.TamanhoBytes != 40 || video.ChaveObjetoVideo != chaveEsperada || video.RecebidoEm != momentoFixo {
			t.Fatalf("video inesperado: %+v", video)
		}
		if !bytes.Equal(cenario.armazenamento.objetos[chaveEsperada], conteudo) {
			t.Fatal("o conteudo gravado nao e o enviado, cabecalho incluido")
		}
		if _, registrado := cenario.repositorio.videos[video.Identificador]; !registrado || len(cenario.repositorio.eventosGravados) != 1 {
			t.Fatal("o video e o evento deviam estar gravados")
		}
		verificarPedidoProcessamento(t, cenario.repositorio.eventosGravados[0], video)
	})

	t.Run("deve aceitar arquivo com exatamente o tamanho maximo", func(t *testing.T) {
		if _, erro := novoCenarioEnvio().enviar("aula.mp4", bytes.NewReader(conteudoMp4ComTamanho(tamanhoMaximoTeste))); erro != nil {
			t.Fatalf("recusou arquivo no limite: %v", erro)
		}
	})

	t.Run("deve recusar arquivo acima do tamanho maximo sem registrar nada", func(t *testing.T) {
		cenario := novoCenarioEnvio()
		_, erro := cenario.enviar("aula.mp4", bytes.NewReader(conteudoMp4ComTamanho(tamanhoMaximoTeste+1)))
		if !errors.Is(erro, dominio.ErroArquivoMuitoGrande) || cenario.repositorio.quantidadeGravacoes != 0 {
			t.Fatalf("esperava ErroArquivoMuitoGrande sem registro, recebeu %v", erro)
		}
	})

	casosRecusados := []struct {
		nome        string
		nomeArquivo string
		conteudo    []byte
	}{
		{"deve recusar extensao nao aceita sem gravar nada", "documento.pdf", conteudoMp4ComTamanho(40)},
		{"deve recusar arquivo cujo conteudo nao e o da extensao", "aula.mp4", []byte("%PDF-1.7 documento renomeado")},
		{"deve recusar arquivo vazio", "aula.mp4", nil},
	}
	for _, caso := range casosRecusados {
		t.Run(caso.nome, func(t *testing.T) {
			cenario := novoCenarioEnvio()
			_, erro := cenario.enviar(caso.nomeArquivo, bytes.NewReader(caso.conteudo))
			if !errors.Is(erro, dominio.ErroFormatoNaoAceito) {
				t.Fatalf("esperava ErroFormatoNaoAceito, recebeu %v", erro)
			}
			if cenario.armazenamento.chamadasGravacao != 0 || cenario.repositorio.quantidadeGravacoes != 0 {
				t.Fatal("um arquivo recusado nao pode chegar ao armazenamento nem ao banco")
			}
		})
	}

	t.Run("deve falhar sem registrar quando o armazenamento falha", func(t *testing.T) {
		cenario := novoCenarioEnvio()
		cenario.armazenamento.erroGravacao = errors.New("armazenamento fora do ar")
		_, erro := cenario.enviar("aula.mp4", bytes.NewReader(conteudoMp4ComTamanho(40)))
		if erro == nil || cenario.repositorio.quantidadeGravacoes != 0 {
			t.Fatalf("esperava erro sem registro, recebeu %v", erro)
		}
	})

	t.Run("deve apagar o objeto gravado quando o registro no banco falha", func(t *testing.T) {
		cenario := novoCenarioEnvio()
		cenario.repositorio.erroRegistro = errors.New("banco fora do ar")
		_, erro := cenario.enviar("aula.mp4", bytes.NewReader(conteudoMp4ComTamanho(40)))
		if erro == nil || len(cenario.armazenamento.objetos) != 0 || len(cenario.armazenamento.chavesApagadas) != 1 {
			t.Fatalf("esperava erro e o objeto apagado, recebeu %v", erro)
		}
	})

	t.Run("deve informar a falha da limpeza junto com a do registro", func(t *testing.T) {
		cenario := novoCenarioEnvio()
		cenario.repositorio.erroRegistro = errors.New("banco fora do ar")
		cenario.armazenamento.erroRemocao = errors.New("armazenamento fora do ar")
		_, erro := cenario.enviar("aula.mp4", bytes.NewReader(conteudoMp4ComTamanho(40)))
		if erro == nil || !strings.Contains(erro.Error(), "banco fora do ar") || !strings.Contains(erro.Error(), "armazenamento fora do ar") {
			t.Fatalf("esperava as duas falhas no erro, recebeu %v", erro)
		}
	})

	t.Run("deve falhar quando a leitura do inicio do arquivo falha", func(t *testing.T) {
		cenario := novoCenarioEnvio()
		_, erro := cenario.enviar("aula.mp4", leitorComFalha{})
		if erro == nil || errors.Is(erro, dominio.ErroFormatoNaoAceito) || cenario.armazenamento.chamadasGravacao != 0 {
			t.Fatalf("esperava a falha de leitura, recebeu %v", erro)
		}
	})
}

func verificarPedidoProcessamento(t *testing.T, evento EventoSaida, video dominio.Video) {
	t.Helper()
	envelope, erro := eventos.Decodificar(evento.Conteudo)
	if erro != nil {
		t.Fatalf("decodificar evento: %v", erro)
	}
	var pedido eventos.VideoEnviado
	if erro := envelope.LerDados(&pedido); erro != nil {
		t.Fatalf("ler dados: %v", erro)
	}
	if evento.ChaveRoteamento != eventos.TipoVideoEnviado || envelope.IdentificadorEvento != evento.IdentificadorEvento ||
		pedido.IdentificadorVideo != video.Identificador || pedido.ChaveObjetoVideo != video.ChaveObjetoVideo {
		t.Fatalf("pedido de processamento inesperado: %+v %+v", evento, pedido)
	}
}

type leitorComFalha struct{}

func (leitorComFalha) Read(destino []byte) (int, error) {
	return 0, errors.New("conexao interrompida")
}
