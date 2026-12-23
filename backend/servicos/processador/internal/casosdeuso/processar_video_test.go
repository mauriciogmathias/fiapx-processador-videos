package casosdeuso

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/dominio"
)

var (
	contexto          = context.Background()
	videoTeste        = uuid.MustParse("0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f")
	chaveOriginal     = "videos/0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f.mp4"
	chaveZipTeste     = "zips/0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f.zip"
	limitesTeste      = dominio.LimitesProcessamento{DuracaoMaxima: 10 * time.Minute}
	erroTemporario    = errors.New("armazenamento fora do ar")
	pedidoTeste       = PedidoProcessamento{IdentificadorVideo: videoTeste, ChaveObjetoVideo: chaveOriginal, Tentativa: 2}
	informacoesTeste  = dominio.InformacoesVideo{NomeFormato: "mov,mp4,m4a,3gp,3g2,mj2", PossuiFluxoVideo: true, Duracao: 3 * time.Second, DuracaoConhecida: true}
	quantidadePadrao  = 3
	tamanhoZipPadrao  = int64(3000)
	limiteFramesTeste = 601
)

type cenarioProcessamento struct {
	armazenamento *armazenamentoTeste
	analisador    *analisadorTeste
	extrator      *extratorTeste
	compactador   *compactadorTeste
	areaTrabalho  *areaTrabalhoTeste
	publicador    *publicadorTeste
}

func novoCenario() *cenarioProcessamento {
	return &cenarioProcessamento{
		armazenamento: novoArmazenamentoTeste(chaveOriginal),
		analisador:    &analisadorTeste{informacoes: informacoesTeste},
		extrator:      &extratorTeste{quantidadeFrames: quantidadePadrao},
		compactador:   &compactadorTeste{},
		areaTrabalho:  &areaTrabalhoTeste{},
		publicador:    &publicadorTeste{},
	}
}

func (cenario *cenarioProcessamento) executar() error {
	return NovoProcessarVideo(DependenciasProcessamento{
		Armazenamento: cenario.armazenamento,
		Analisador:    cenario.analisador,
		Extrator:      cenario.extrator,
		Compactador:   cenario.compactador,
		AreaTrabalho:  cenario.areaTrabalho,
		Publicador:    cenario.publicador,
	}, limitesTeste).Executar(contexto, pedidoTeste)
}

// conferirSemResultado garante que nada alem do inicio foi publicado e que a pasta foi liberada.
func (cenario *cenarioProcessamento) conferirSemResultado(t *testing.T) {
	t.Helper()
	if len(cenario.publicador.processados) != 0 || len(cenario.publicador.falhas) != 0 {
		t.Fatalf("nao devia publicar resultado: processados=%v falhas=%v", cenario.publicador.processados, cenario.publicador.falhas)
	}
	cenario.conferirPastaLiberada(t)
}

func (cenario *cenarioProcessamento) conferirPastaLiberada(t *testing.T) {
	t.Helper()
	if len(cenario.areaTrabalho.liberadas) != 1 || cenario.areaTrabalho.liberadas[0] != pastaTrabalhoTeste {
		t.Fatalf("a pasta de trabalho devia ser liberada uma vez: %v", cenario.areaTrabalho.liberadas)
	}
}

func TestProcessarVideoComSucesso(t *testing.T) {
	t.Run("deve publicar o inicio, extrair os frames, gravar o zip na chave fixa e publicar o resultado (RF02)", func(t *testing.T) {
		cenario := novoCenario()
		zipGravadoAoLiberar := false
		cenario.areaTrabalho.aoLiberar = func() { zipGravadoAoLiberar = cenario.armazenamento.gravados[chaveZipTeste] != "" }
		if erro := cenario.executar(); erro != nil {
			t.Fatalf("esperava sucesso, recebeu %v", erro)
		}
		if !zipGravadoAoLiberar {
			t.Fatal("a pasta so pode ser liberada depois de o zip ser gravado")
		}
		if len(cenario.publicador.processando) != 1 || cenario.publicador.processando[0] != (inicioPublicado{videoTeste, pedidoTeste.Tentativa}) {
			t.Fatalf("o inicio devia ser publicado com o video e a tentativa: %v", cenario.publicador.processando)
		}
		esperado := ResultadoProcessamento{
			IdentificadorVideo: videoTeste, ChaveObjetoZip: chaveZipTeste,
			Resumo: ResumoZip{QuantidadeFrames: quantidadePadrao, TamanhoBytes: tamanhoZipPadrao}, Tentativa: pedidoTeste.Tentativa,
		}
		if len(cenario.publicador.processados) != 1 || cenario.publicador.processados[0] != esperado {
			t.Fatalf("resultado inesperado: %+v", cenario.publicador.processados)
		}
		caminhoZip := pastaTrabalhoTeste + "/frames.zip"
		if cenario.armazenamento.gravados[chaveZipTeste] != caminhoZip || !slices.Equal(cenario.compactador.zipsGerados, []string{caminhoZip}) {
			t.Fatalf("o zip gerado devia ser gravado na chave fixa: gerados=%v gravados=%v", cenario.compactador.zipsGerados, cenario.armazenamento.gravados)
		}
		cenario.conferirPastaLiberada(t)
	})

	t.Run("deve baixar o original para a pasta de trabalho e analisar esse arquivo", func(t *testing.T) {
		cenario := novoCenario()
		if erro := cenario.executar(); erro != nil {
			t.Fatal(erro)
		}
		caminhoVideo := pastaTrabalhoTeste + "/video"
		if cenario.armazenamento.baixados[chaveOriginal] != caminhoVideo || len(cenario.analisador.analisados) != 1 || cenario.analisador.analisados[0] != caminhoVideo {
			t.Fatalf("baixados=%v analisados=%v", cenario.armazenamento.baixados, cenario.analisador.analisados)
		}
	})

	t.Run("deve pedir ao ffmpeg um frame alem do maximo, com o formato aprovado pelo ffprobe (RL14)", func(t *testing.T) {
		cenario := novoCenario()
		if erro := cenario.executar(); erro != nil {
			t.Fatal(erro)
		}
		esperada := chamadaExtracao{pastaTrabalhoTeste + "/video", informacoesTeste, pastaTrabalhoTeste + "/frames", limiteFramesTeste}
		if len(cenario.extrator.chamadas) != 1 || cenario.extrator.chamadas[0] != esperada {
			t.Fatalf("extracao inesperada: %+v", cenario.extrator.chamadas)
		}
		framesEsperados := []string{esperada.pastaFrames + "/frame_0001.png", esperada.pastaFrames + "/frame_0002.png", esperada.pastaFrames + "/frame_0003.png"}
		if !slices.Equal(cenario.compactador.framesCompactados, framesEsperados) {
			t.Fatalf("todos os frames deviam ir para o zip: %v", cenario.compactador.framesCompactados)
		}
	})
}

func TestProcessarVideoComZipExistente(t *testing.T) {
	t.Run("deve republicar o resultado sem baixar o original quando o zip ja existe", func(t *testing.T) {
		cenario := novoCenario()
		cenario.armazenamento = novoArmazenamentoTeste(chaveZipTeste)
		cenario.compactador.resumoExistente, cenario.compactador.existenteValido = ResumoZip{QuantidadeFrames: 7, TamanhoBytes: 7000}, true
		if erro := cenario.executar(); erro != nil {
			t.Fatalf("esperava sucesso, recebeu %v", erro)
		}
		if len(cenario.publicador.processados) != 1 || cenario.publicador.processados[0].Resumo != cenario.compactador.resumoExistente {
			t.Fatalf("devia republicar o resumo do zip existente: %+v", cenario.publicador.processados)
		}
		if !slices.Equal(cenario.compactador.zipsLidos, []string{cenario.armazenamento.baixados[chaveZipTeste]}) {
			t.Fatalf("devia ler o zip que baixou: lidos=%v baixados=%v", cenario.compactador.zipsLidos, cenario.armazenamento.baixados)
		}
		if len(cenario.analisador.analisados) != 0 || len(cenario.armazenamento.gravados) != 0 {
			t.Fatalf("nao devia refazer o trabalho: analisados=%v gravados=%v", cenario.analisador.analisados, cenario.armazenamento.gravados)
		}
		cenario.conferirPastaLiberada(t)
	})

	t.Run("deve processar de novo e sobrescrever o zip existente que nao abre", func(t *testing.T) {
		cenario := novoCenario()
		cenario.armazenamento = novoArmazenamentoTeste(chaveZipTeste, chaveOriginal)
		if erro := cenario.executar(); erro != nil {
			t.Fatalf("esperava sucesso, recebeu %v", erro)
		}
		if len(cenario.compactador.zipsLidos) != 1 || cenario.armazenamento.gravados[chaveZipTeste] == "" {
			t.Fatalf("devia ler o zip existente e gravar um novo: lidos=%v gravados=%v", cenario.compactador.zipsLidos, cenario.armazenamento.gravados)
		}
		if len(cenario.publicador.processados) != 1 || cenario.publicador.processados[0].Resumo.QuantidadeFrames != quantidadePadrao {
			t.Fatalf("resultado inesperado: %+v", cenario.publicador.processados)
		}
	})

	t.Run("deve repetir a mensagem quando a consulta ao zip existente falha", func(t *testing.T) {
		cenario := novoCenario()
		cenario.armazenamento.errosBaixar[chaveZipTeste] = erroTemporario
		erro := cenario.executar()
		if !errors.Is(erro, erroTemporario) || errors.Is(erro, ErroFalhaPermanente) {
			t.Fatalf("esperava o erro temporario, recebeu %v", erro)
		}
		if len(cenario.analisador.analisados) != 0 {
			t.Fatal("nao devia processar sem saber se o zip existe")
		}
		cenario.conferirSemResultado(t)
	})
}

func TestProcessarVideoComFalhaPermanente(t *testing.T) {
	casos := []struct {
		nome         string
		prepararErro func(cenario *cenarioProcessamento)
		motivo       error
	}{
		{"deve publicar VIDEO_ILEGIVEL quando o ffprobe nao reconhece o arquivo", func(cenario *cenarioProcessamento) {
			cenario.analisador.erro = dominio.ErroVideoIlegivel
		}, dominio.ErroVideoIlegivel},
		{"deve publicar FORMATO_NAO_PERMITIDO quando o formato real esta fora da lista", func(cenario *cenarioProcessamento) {
			cenario.analisador.informacoes.NomeFormato = "gif"
		}, dominio.ErroFormatoNaoPermitido},
		{"deve publicar DURACAO_EXCEDIDA quando o ffprobe ve o video longo demais (RL14)", func(cenario *cenarioProcessamento) {
			cenario.analisador.informacoes.Duracao = 11 * time.Minute
		}, dominio.ErroDuracaoExcedida},
		{"deve publicar DURACAO_EXCEDIDA quando sai um frame alem do maximo num video sem duracao conhecida", func(cenario *cenarioProcessamento) {
			cenario.analisador.informacoes.DuracaoConhecida = false
			cenario.extrator.quantidadeFrames = limiteFramesTeste
		}, dominio.ErroDuracaoExcedida},
		{"deve publicar VIDEO_ILEGIVEL quando nenhum frame sai do video", func(cenario *cenarioProcessamento) {
			cenario.extrator.quantidadeFrames = 0
		}, dominio.ErroVideoIlegivel},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			cenario := novoCenario()
			caso.prepararErro(cenario)
			erro := cenario.executar()
			if !errors.Is(erro, ErroFalhaPermanente) || !errors.Is(erro, caso.motivo) {
				t.Fatalf("esperava falha permanente com %v, recebeu %v", caso.motivo, erro)
			}
			esperada := falhaPublicada{videoTeste, caso.motivo, pedidoTeste.Tentativa}
			if len(cenario.publicador.falhas) != 1 || cenario.publicador.falhas[0] != esperada {
				t.Fatalf("falha publicada inesperada: %+v", cenario.publicador.falhas)
			}
			if len(cenario.publicador.processados) != 0 || len(cenario.armazenamento.gravados) != 0 {
				t.Fatal("nao devia gravar nem publicar resultado")
			}
			cenario.conferirPastaLiberada(t)
		})
	}

	t.Run("deve repetir a mensagem quando a publicacao da falha permanente nao e aceita", func(t *testing.T) {
		cenario := novoCenario()
		cenario.analisador.erro = dominio.ErroVideoIlegivel
		cenario.publicador.erroFalhou = erroTemporario
		erro := cenario.executar()
		if !errors.Is(erro, erroTemporario) || errors.Is(erro, ErroFalhaPermanente) || errors.Is(erro, dominio.ErroVideoIlegivel) {
			t.Fatalf("esperava so o erro temporario da publicacao, recebeu %v", erro)
		}
		cenario.conferirPastaLiberada(t)
	})
}

func TestProcessarVideoSemOriginal(t *testing.T) {
	t.Run("deve descartar sem publicar falha quando o original e o zip nao existem", func(t *testing.T) {
		cenario := novoCenario()
		cenario.armazenamento = novoArmazenamentoTeste()
		erro := cenario.executar()
		if !errors.Is(erro, ErroVideoOriginalAusente) || errors.Is(erro, ErroFalhaPermanente) {
			t.Fatalf("esperava ErroVideoOriginalAusente, recebeu %v", erro)
		}
		cenario.conferirSemResultado(t)
	})
}

func TestProcessarVideoComFalhaTemporaria(t *testing.T) {
	casos := []struct {
		nome         string
		prepararErro func(cenario *cenarioProcessamento)
	}{
		{"deve repetir quando o download do original falha", func(cenario *cenarioProcessamento) {
			cenario.armazenamento.errosBaixar[chaveOriginal] = erroTemporario
		}},
		{"deve repetir quando o ffprobe nao roda", func(cenario *cenarioProcessamento) {
			cenario.analisador.erro = erroTemporario
		}},
		{"deve repetir quando o ffmpeg falha ou passa do tempo maximo", func(cenario *cenarioProcessamento) {
			cenario.extrator.erro = erroTemporario
		}},
		{"deve repetir quando a geracao do zip falha", func(cenario *cenarioProcessamento) {
			cenario.compactador.erroCompactar = erroTemporario
		}},
		{"deve repetir quando a gravacao do zip falha", func(cenario *cenarioProcessamento) {
			cenario.armazenamento.erroGravar = erroTemporario
		}},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			cenario := novoCenario()
			caso.prepararErro(cenario)
			erro := cenario.executar()
			if !errors.Is(erro, erroTemporario) || errors.Is(erro, ErroFalhaPermanente) || errors.Is(erro, ErroVideoOriginalAusente) {
				t.Fatalf("esperava o erro temporario, recebeu %v", erro)
			}
			cenario.conferirSemResultado(t)
		})
	}

	t.Run("deve repetir quando a publicacao do resultado nao e aceita, com o zip ja gravado", func(t *testing.T) {
		cenario := novoCenario()
		cenario.publicador.erroProcessado = erroTemporario
		if erro := cenario.executar(); !errors.Is(erro, erroTemporario) {
			t.Fatalf("esperava o erro temporario, recebeu %v", erro)
		}
		if cenario.armazenamento.gravados[chaveZipTeste] == "" {
			t.Fatal("o zip devia estar gravado para a nova tentativa so republicar")
		}
		cenario.conferirPastaLiberada(t)
	})

	t.Run("deve repetir sem criar a pasta quando a publicacao do inicio nao e aceita", func(t *testing.T) {
		cenario := novoCenario()
		cenario.publicador.erroProcessando = erroTemporario
		if erro := cenario.executar(); !errors.Is(erro, erroTemporario) {
			t.Fatalf("esperava o erro temporario, recebeu %v", erro)
		}
		if cenario.areaTrabalho.criadas != 0 || len(cenario.armazenamento.baixados) != 0 {
			t.Fatal("nao devia comecar o trabalho")
		}
	})

	t.Run("deve repetir quando a pasta de trabalho nao pode ser criada", func(t *testing.T) {
		cenario := novoCenario()
		cenario.areaTrabalho.erroCriar = erroTemporario
		if erro := cenario.executar(); !errors.Is(erro, erroTemporario) {
			t.Fatalf("esperava o erro temporario, recebeu %v", erro)
		}
		if len(cenario.armazenamento.baixados) != 0 || len(cenario.areaTrabalho.liberadas) != 0 {
			t.Fatal("nao devia baixar nada nem liberar uma pasta que nao existe")
		}
	})
}
