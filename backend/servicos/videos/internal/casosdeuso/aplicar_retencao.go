package casosdeuso

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/videos/internal/dominio"
)

type ConfiguracaoRetencao struct {
	// Prazo de guarda do zip, ou do original com ERRO, depois do status final (RL15).
	Prazo time.Duration
	// MargemObjetosOrfaos protege o envio em andamento: o objeto ja foi gravado, mas o video
	// ainda nao foi registrado no banco.
	MargemObjetosOrfaos time.Duration
	TamanhoLote         int
}

// ResultadoRetencao conta o que um ciclo apagou; Executou e false quando outra replica estava
// limpando.
type ResultadoRetencao struct {
	Executou              bool
	ArquivosExpirados     int
	OriginaisApagados     int
	ObjetosOrfaosApagados int
	EventosOutboxApagados int64
}

// AplicarRetencao e a limpeza periodica (ADR 0013, fluxo 6 de docs/arquitetura/sequencias.md): uma
// replica por vez apaga os arquivos vencidos, os originais que ficaram para tras, os objetos
// orfaos e os eventos ja publicados da outbox. Os passos sao independentes: a falha de um nao
// impede os outros, e o que falhar e tentado de novo no proximo ciclo.
type AplicarRetencao struct {
	trava         TravaExclusiva
	consultas     ConsultasRetencao
	repositorio   RepositorioVideos
	armazenamento ArmazenamentoObjetos
	configuracao  ConfiguracaoRetencao
	obterAgora    func() time.Time
}

func NovoAplicarRetencao(trava TravaExclusiva, consultas ConsultasRetencao, repositorio RepositorioVideos, armazenamento ArmazenamentoObjetos, configuracao ConfiguracaoRetencao, obterAgora func() time.Time) *AplicarRetencao {
	return &AplicarRetencao{trava: trava, consultas: consultas, repositorio: repositorio, armazenamento: armazenamento, configuracao: configuracao, obterAgora: obterAgora}
}

func (casoDeUso *AplicarRetencao) Executar(contexto context.Context) (ResultadoRetencao, error) {
	var resultado ResultadoRetencao
	executou, erro := casoDeUso.trava.ExecutarComExclusividade(contexto, func(contexto context.Context) error {
		agora := casoDeUso.obterAgora().UTC()
		var errosPassos []error
		executarPasso := func(quantidadeTratada *int, passo func(contexto context.Context, agora time.Time) (int, error)) {
			quantidade, erro := passo(contexto, agora)
			*quantidadeTratada = quantidade
			if erro != nil {
				errosPassos = append(errosPassos, erro)
			}
		}
		executarPasso(&resultado.ArquivosExpirados, casoDeUso.expirarArquivosVencidos)
		executarPasso(&resultado.OriginaisApagados, casoDeUso.apagarOriginaisPendentes)
		executarPasso(&resultado.ObjetosOrfaosApagados, casoDeUso.apagarObjetosOrfaos)
		eventosApagados, erro := casoDeUso.consultas.ApagarEventosPublicadosAntesDe(contexto, agora.Add(-casoDeUso.configuracao.Prazo))
		resultado.EventosOutboxApagados = eventosApagados
		if erro != nil {
			errosPassos = append(errosPassos, fmt.Errorf("limpar a outbox: %w", erro))
		}
		return errors.Join(errosPassos...)
	})
	resultado.Executou = executou
	return resultado, erro
}

// expirarArquivosVencidos apaga primeiro os objetos e so depois registra a expiracao: se o
// registro falhar, o proximo ciclo apaga de novo, sem efeito, e registra.
func (casoDeUso *AplicarRetencao) expirarArquivosVencidos(contexto context.Context, agora time.Time) (int, error) {
	vencidos, erro := casoDeUso.consultas.ListarRetencaoVencida(contexto, agora.Add(-casoDeUso.configuracao.Prazo), casoDeUso.configuracao.TamanhoLote)
	if erro != nil {
		return 0, fmt.Errorf("listar arquivos vencidos: %w", erro)
	}
	return casoDeUso.tratarCadaVideo(contexto, vencidos, func(video dominio.Video) error {
		for _, chave := range video.ChavesObjetosGuardados() {
			if erro := casoDeUso.armazenamento.ApagarObjeto(contexto, chave); erro != nil {
				return erro
			}
		}
		return casoDeUso.registrar(contexto, video.Identificador, func(videoTravado *dominio.Video) bool {
			return videoTravado.MarcarArquivosExpirados(agora)
		})
	})
}

// apagarOriginaisPendentes repete a exclusao que falhou na conclusao do video (RL15).
func (casoDeUso *AplicarRetencao) apagarOriginaisPendentes(contexto context.Context, agora time.Time) (int, error) {
	pendentes, erro := casoDeUso.consultas.ListarOriginaisPendentes(contexto, casoDeUso.configuracao.TamanhoLote)
	if erro != nil {
		return 0, fmt.Errorf("listar originais pendentes: %w", erro)
	}
	return casoDeUso.tratarCadaVideo(contexto, pendentes, func(video dominio.Video) error {
		if erro := casoDeUso.armazenamento.ApagarObjeto(contexto, video.ChaveObjetoVideo); erro != nil {
			return erro
		}
		return casoDeUso.registrar(contexto, video.Identificador, func(videoTravado *dominio.Video) bool {
			return videoTravado.MarcarVideoOriginalApagado(agora)
		})
	})
}

// apagarObjetosOrfaos remove os videos gravados cujo registro no banco falhou (RF05). Toda a
// listagem e conferida, em lotes, porque os videos ainda guardados (em andamento ou com ERRO
// dentro do prazo) tambem aparecem nela.
func (casoDeUso *AplicarRetencao) apagarObjetosOrfaos(contexto context.Context, agora time.Time) (int, error) {
	chaves, erro := casoDeUso.armazenamento.ListarChavesAntigas(contexto, dominio.PrefixoObjetosVideo, agora.Add(-casoDeUso.configuracao.MargemObjetosOrfaos))
	if erro != nil {
		return 0, fmt.Errorf("listar objetos antigos: %w", erro)
	}
	chavesPorVideo := map[uuid.UUID]string{}
	for _, chave := range chaves {
		if identificador, valida := dominio.ExtrairIdentificadorDaChaveVideo(chave); valida {
			chavesPorVideo[identificador] = chave
		}
	}
	identificadores := make([]uuid.UUID, 0, len(chavesPorVideo))
	for identificador := range chavesPorVideo {
		identificadores = append(identificadores, identificador)
	}
	quantidadeApagados := 0
	var errosOrfaos []error
	for inicio := 0; inicio < len(identificadores); inicio += casoDeUso.configuracao.TamanhoLote {
		lote := identificadores[inicio:min(inicio+casoDeUso.configuracao.TamanhoLote, len(identificadores))]
		orfaos, erro := casoDeUso.consultas.FiltrarInexistentes(contexto, lote)
		if erro != nil {
			errosOrfaos = append(errosOrfaos, fmt.Errorf("conferir objetos orfaos: %w", erro))
			continue
		}
		for _, identificador := range orfaos {
			if erro := casoDeUso.armazenamento.ApagarObjeto(contexto, chavesPorVideo[identificador]); erro != nil {
				errosOrfaos = append(errosOrfaos, fmt.Errorf("apagar objeto orfao %s: %w", chavesPorVideo[identificador], erro))
				continue
			}
			quantidadeApagados++
		}
	}
	return quantidadeApagados, errors.Join(errosOrfaos...)
}

// tratarCadaVideo segue para o proximo video quando um falha, e devolve quantos deram certo.
func (casoDeUso *AplicarRetencao) tratarCadaVideo(contexto context.Context, videos []dominio.Video, tratar func(video dominio.Video) error) (int, error) {
	quantidadeTratados := 0
	var errosVideos []error
	for _, video := range videos {
		if erro := tratar(video); erro != nil {
			errosVideos = append(errosVideos, fmt.Errorf("video %s: %w", video.Identificador, erro))
			continue
		}
		quantidadeTratados++
	}
	return quantidadeTratados, errors.Join(errosVideos...)
}

func (casoDeUso *AplicarRetencao) registrar(contexto context.Context, identificadorVideo uuid.UUID, marcar func(video *dominio.Video) bool) error {
	return casoDeUso.repositorio.AlterarVideo(contexto, identificadorVideo, func(video *dominio.Video) (bool, []EventoSaida, error) {
		return marcar(video), nil, nil
	})
}
