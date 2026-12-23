package casosdeuso

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

var configuracaoRetencaoTeste = ConfiguracaoRetencao{Prazo: 7 * 24 * time.Hour, MargemObjetosOrfaos: time.Hour, TamanhoLote: 2}

type cenarioRetencao struct {
	trava         *travaEmMemoria
	consultas     *consultasRetencaoEmMemoria
	repositorio   *repositorioVideosEmMemoria
	armazenamento *armazenamentoEmMemoria
	retencao      *AplicarRetencao
}

// momentoRetencao fica oito dias depois de momentoFixo: os videos finalizados em momentoFixo ja
// passaram do prazo de sete dias.
var momentoRetencao = momentoFixo.Add(8 * 24 * time.Hour)

func novoCenarioRetencao() cenarioRetencao {
	repositorio := novoRepositorioVideosEmMemoria()
	armazenamento := novoArmazenamentoEmMemoria()
	consultas := &consultasRetencaoEmMemoria{repositorio: repositorio}
	trava := &travaEmMemoria{}
	return cenarioRetencao{
		trava:         trava,
		consultas:     consultas,
		repositorio:   repositorio,
		armazenamento: armazenamento,
		retencao:      NovoAplicarRetencao(trava, consultas, repositorio, armazenamento, configuracaoRetencaoTeste, func() time.Time { return momentoRetencao }),
	}
}

// guardarVideo registra o video e coloca no armazenamento os objetos que ele ainda guarda.
func (cenario cenarioRetencao) guardarVideo(t *testing.T, status dominio.Status, finalizadoEm time.Time) dominio.Video {
	t.Helper()
	identificador := uuid.NewV7()
	video := dominio.NovoVideoRecebido(identificador, donoEnvio, "aula.mp4", 1024, dominio.MontarChaveObjetoVideo(identificador, ".mp4"), finalizadoEm)
	switch status {
	case dominio.StatusConcluido:
		if _, erro := video.MarcarConcluido("zips/"+identificador.String()+".zip", 10, finalizadoEm); erro != nil {
			t.Fatal(erro)
		}
	case dominio.StatusErro:
		if _, erro := video.MarcarErro(dominio.MotivoFalhaProcessamento, finalizadoEm); erro != nil {
			t.Fatal(erro)
		}
	}
	for _, chave := range video.ChavesObjetosGuardados() {
		cenario.armazenamento.objetos[chave] = []byte("conteudo")
	}
	cenario.repositorio.videos[identificador] = video
	return video
}

func (cenario cenarioRetencao) videoGravado(video dominio.Video) dominio.Video {
	return cenario.repositorio.videos[video.Identificador]
}

func (cenario cenarioRetencao) objetoGuardado(chave string) bool {
	_, existe := cenario.armazenamento.objetos[chave]
	return existe
}

func TestAplicarRetencaoArquivosVencidos(t *testing.T) {
	contexto := context.Background()

	t.Run("deve apagar o zip e o original vencidos e registrar a expiracao sem mudar o status", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		concluido := cenario.guardarVideo(t, dominio.StatusConcluido, momentoFixo)
		comErro := cenario.guardarVideo(t, dominio.StatusErro, momentoFixo)
		resultado, erro := cenario.retencao.Executar(contexto)
		if erro != nil || !resultado.Executou || resultado.ArquivosExpirados != 2 {
			t.Fatalf("resultado=%+v erro=%v", resultado, erro)
		}
		for _, video := range []dominio.Video{concluido, comErro} {
			gravado := cenario.videoGravado(video)
			if gravado.Status != video.Status || !gravado.ArquivosExpiradosEm.Equal(momentoRetencao) {
				t.Fatalf("video nao expirado como esperado: %+v", gravado)
			}
			for _, chave := range video.ChavesObjetosGuardados() {
				if cenario.objetoGuardado(chave) {
					t.Fatalf("o objeto %s devia ter sido apagado", chave)
				}
			}
		}
	})

	t.Run("deve apagar o zip que o processador gravou para um video que terminou com ERRO", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		comErro := cenario.guardarVideo(t, dominio.StatusErro, momentoFixo)
		chaveZip := dominio.MontarChaveObjetoZip(comErro.Identificador)
		if !cenario.objetoGuardado(chaveZip) {
			t.Fatal("o cenario devia ter o zip gravado pelo processador")
		}
		if _, erro := cenario.retencao.Executar(contexto); erro != nil || cenario.objetoGuardado(chaveZip) {
			t.Fatalf("o zip do video com ERRO devia ter sido apagado: erro=%v", erro)
		}
	})

	t.Run("nao deve tocar nos videos dentro do prazo nem nos que ainda estao em andamento", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		dentroDoPrazo := cenario.guardarVideo(t, dominio.StatusErro, momentoRetencao.Add(-time.Hour))
		emAndamento := cenario.guardarVideo(t, dominio.StatusProcessando, momentoFixo)
		if _, erro := cenario.retencao.Executar(contexto); erro != nil {
			t.Fatalf("executar: %v", erro)
		}
		for _, video := range []dominio.Video{dentroDoPrazo, emAndamento} {
			if cenario.videoGravado(video).ArquivosExpirados() || !cenario.objetoGuardado(video.ChaveObjetoVideo) {
				t.Fatalf("o video nao devia expirar: %+v", cenario.videoGravado(video))
			}
		}
	})

	t.Run("deve deixar sem registro o video cujo objeto nao foi apagado e seguir com os outros", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		comFalha := cenario.guardarVideo(t, dominio.StatusErro, momentoFixo)
		semFalha := cenario.guardarVideo(t, dominio.StatusErro, momentoFixo)
		cenario.armazenamento.chavesFalhaRemocao = map[string]bool{comFalha.ChaveObjetoVideo: true}
		resultado, erro := cenario.retencao.Executar(contexto)
		if erro == nil || resultado.ArquivosExpirados != 1 {
			t.Fatalf("esperava uma falha e uma expiracao: resultado=%+v erro=%v", resultado, erro)
		}
		if cenario.videoGravado(comFalha).ArquivosExpirados() || !cenario.videoGravado(semFalha).ArquivosExpirados() {
			t.Fatal("so o video sem falha devia expirar")
		}
	})

	t.Run("deve tratar no maximo um lote por ciclo", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		for range configuracaoRetencaoTeste.TamanhoLote + 1 {
			cenario.guardarVideo(t, dominio.StatusErro, momentoFixo)
		}
		resultado, erro := cenario.retencao.Executar(contexto)
		if erro != nil || resultado.ArquivosExpirados != configuracaoRetencaoTeste.TamanhoLote {
			t.Fatalf("resultado=%+v erro=%v", resultado, erro)
		}
	})
}

func TestAplicarRetencaoOriginaisPendentes(t *testing.T) {
	contexto := context.Background()

	t.Run("deve apagar o original de um concluido dentro do prazo e manter o zip", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		video := cenario.guardarVideo(t, dominio.StatusConcluido, momentoRetencao.Add(-time.Hour))
		resultado, erro := cenario.retencao.Executar(contexto)
		if erro != nil || resultado.OriginaisApagados != 1 {
			t.Fatalf("resultado=%+v erro=%v", resultado, erro)
		}
		gravado := cenario.videoGravado(video)
		if cenario.objetoGuardado(video.ChaveObjetoVideo) || !cenario.objetoGuardado(video.ChaveObjetoZip) || !gravado.VideoOriginalApagadoEm.Equal(momentoRetencao) || gravado.ArquivosExpirados() {
			t.Fatalf("so o original devia ser apagado: %+v", gravado)
		}
	})

	t.Run("deve deixar o original pendente quando o armazenamento falha", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		video := cenario.guardarVideo(t, dominio.StatusConcluido, momentoRetencao.Add(-time.Hour))
		cenario.armazenamento.chavesFalhaRemocao = map[string]bool{video.ChaveObjetoVideo: true}
		resultado, erro := cenario.retencao.Executar(contexto)
		if erro == nil || resultado.OriginaisApagados != 0 || !originalPendente(cenario.videoGravado(video)) {
			t.Fatalf("o original devia continuar pendente: resultado=%+v erro=%v", resultado, erro)
		}
	})

	t.Run("deve deixar o original pendente quando o registro da exclusao falha", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		video := cenario.guardarVideo(t, dominio.StatusConcluido, momentoRetencao.Add(-time.Hour))
		cenario.repositorio.erroAlteracao = errors.New("banco fora do ar")
		if _, erro := cenario.retencao.Executar(contexto); erro == nil {
			t.Fatal("esperava a falha do registro")
		}
		if !originalPendente(cenario.videoGravado(video)) {
			t.Fatal("o original devia continuar pendente para o proximo ciclo")
		}
	})
}

func TestAplicarRetencaoObjetosOrfaos(t *testing.T) {
	contexto := context.Background()

	t.Run("deve apagar so os objetos antigos sem video no banco, conferindo em lotes", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		registrado := cenario.guardarVideo(t, dominio.StatusProcessando, momentoFixo)
		orfaos := []string{dominio.MontarChaveObjetoVideo(uuid.NewV7(), ".mp4"), dominio.MontarChaveObjetoVideo(uuid.NewV7(), ".mkv"), dominio.MontarChaveObjetoVideo(uuid.NewV7(), ".avi")}
		cenario.armazenamento.chavesAntigas = append([]string{registrado.ChaveObjetoVideo, "videos/sem-formato.mp4"}, orfaos...)
		resultado, erro := cenario.retencao.Executar(contexto)
		if erro != nil || resultado.ObjetosOrfaosApagados != len(orfaos) {
			t.Fatalf("resultado=%+v erro=%v", resultado, erro)
		}
		for _, chave := range orfaos {
			if !slices.Contains(cenario.armazenamento.chavesApagadas, chave) {
				t.Fatalf("o orfao %s devia ser apagado", chave)
			}
		}
		if slices.Contains(cenario.armazenamento.chavesApagadas, registrado.ChaveObjetoVideo) || slices.Contains(cenario.armazenamento.chavesApagadas, "videos/sem-formato.mp4") {
			t.Fatal("so os orfaos do servico podiam ser apagados")
		}
		if cenario.armazenamento.prefixoListado != dominio.PrefixoObjetosVideo || !cenario.armazenamento.limiteListagem.Equal(momentoRetencao.Add(-time.Hour)) {
			t.Fatalf("listagem com prefixo %q e limite %v", cenario.armazenamento.prefixoListado, cenario.armazenamento.limiteListagem)
		}
	})

	t.Run("deve seguir com os outros orfaos quando a exclusao de um falha", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		orfaoComFalha := dominio.MontarChaveObjetoVideo(uuid.NewV7(), ".mp4")
		orfaoSemFalha := dominio.MontarChaveObjetoVideo(uuid.NewV7(), ".mp4")
		cenario.armazenamento.chavesAntigas = []string{orfaoComFalha, orfaoSemFalha}
		cenario.armazenamento.chavesFalhaRemocao = map[string]bool{orfaoComFalha: true}
		resultado, erro := cenario.retencao.Executar(contexto)
		if erro == nil || resultado.ObjetosOrfaosApagados != 1 {
			t.Fatalf("resultado=%+v erro=%v", resultado, erro)
		}
	})

	t.Run("deve seguir para o proximo lote quando a conferencia de um lote no banco falha", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		for range configuracaoRetencaoTeste.TamanhoLote + 1 {
			cenario.armazenamento.chavesAntigas = append(cenario.armazenamento.chavesAntigas, dominio.MontarChaveObjetoVideo(uuid.NewV7(), ".mp4"))
		}
		cenario.consultas.erroFiltro, cenario.consultas.lotesComFalhaNoFiltro = errors.New("banco fora do ar"), 1
		resultado, erro := cenario.retencao.Executar(contexto)
		if !errors.Is(erro, cenario.consultas.erroFiltro) || resultado.ObjetosOrfaosApagados != 1 {
			t.Fatalf("esperava apagar so o orfao do segundo lote: resultado=%+v erro=%v", resultado, erro)
		}
	})

	t.Run("nao deve apagar nada quando a conferencia no banco falha", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		cenario.armazenamento.chavesAntigas = []string{dominio.MontarChaveObjetoVideo(uuid.NewV7(), ".mp4")}
		cenario.consultas.erroFiltro, cenario.consultas.lotesComFalhaNoFiltro = errors.New("banco fora do ar"), 1
		resultado, erro := cenario.retencao.Executar(contexto)
		if erro == nil || resultado.ObjetosOrfaosApagados != 0 || len(cenario.armazenamento.chavesApagadas) != 0 {
			t.Fatalf("resultado=%+v erro=%v apagadas=%v", resultado, erro, cenario.armazenamento.chavesApagadas)
		}
	})
}

func TestAplicarRetencaoCiclo(t *testing.T) {
	contexto := context.Background()

	t.Run("deve limpar da outbox os eventos publicados antes do prazo", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		cenario.consultas.eventosOutboxApagados = 5
		resultado, erro := cenario.retencao.Executar(contexto)
		if erro != nil || resultado.EventosOutboxApagados != 5 || !cenario.consultas.limiteOutboxRecebido.Equal(momentoRetencao.Add(-configuracaoRetencaoTeste.Prazo)) {
			t.Fatalf("resultado=%+v erro=%v limite=%v", resultado, erro, cenario.consultas.limiteOutboxRecebido)
		}
	})

	t.Run("deve pular o ciclo quando outra replica esta limpando", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		video := cenario.guardarVideo(t, dominio.StatusErro, momentoFixo)
		cenario.trava.ocupada = true
		resultado, erro := cenario.retencao.Executar(contexto)
		if erro != nil || resultado.Executou || cenario.videoGravado(video).ArquivosExpirados() {
			t.Fatalf("o ciclo devia ser pulado: resultado=%+v erro=%v", resultado, erro)
		}
	})

	t.Run("deve executar todos os passos e juntar as falhas de cada um", func(t *testing.T) {
		cenario := novoCenarioRetencao()
		erroVencidos, erroPendentes := errors.New("falha nos vencidos"), errors.New("falha nos pendentes")
		erroListagem, erroOutbox := errors.New("falha na listagem"), errors.New("falha na outbox")
		cenario.consultas.erroListagemVencidos, cenario.consultas.erroListagemPendentes = erroVencidos, erroPendentes
		cenario.armazenamento.erroListagem, cenario.consultas.erroLimpezaOutbox = erroListagem, erroOutbox
		_, erro := cenario.retencao.Executar(contexto)
		for _, esperado := range []error{erroVencidos, erroPendentes, erroListagem, erroOutbox} {
			if !errors.Is(erro, esperado) {
				t.Fatalf("esperava %v dentro de %v", esperado, erro)
			}
		}
	})
}
