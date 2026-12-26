package casosdeuso

import (
	"context"
	"fmt"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/dominio"
)

// armazenamentoTeste guarda so quais chaves existem: o caso de uso nunca le os arquivos baixados,
// quem le sao os adaptadores.
type armazenamentoTeste struct {
	chavesExistentes map[string]bool
	errosBaixar      map[string]error
	erroGravar       error
	baixados         map[string]string
	gravados         map[string]string
}

func novoArmazenamentoTeste(chavesExistentes ...string) *armazenamentoTeste {
	armazenamento := &armazenamentoTeste{
		chavesExistentes: map[string]bool{},
		errosBaixar:      map[string]error{},
		baixados:         map[string]string{},
		gravados:         map[string]string{},
	}
	for _, chave := range chavesExistentes {
		armazenamento.chavesExistentes[chave] = true
	}
	return armazenamento
}

func (armazenamento *armazenamentoTeste) BaixarParaArquivo(contexto context.Context, chave string, caminhoDestino string) error {
	if erro := armazenamento.errosBaixar[chave]; erro != nil {
		return erro
	}
	if !armazenamento.chavesExistentes[chave] {
		return fmt.Errorf("baixar %s: %w", chave, ErroObjetoInexistente)
	}
	armazenamento.baixados[chave] = caminhoDestino
	return nil
}

func (armazenamento *armazenamentoTeste) GravarArquivo(contexto context.Context, chave string, caminhoOrigem string) error {
	if armazenamento.erroGravar != nil {
		return armazenamento.erroGravar
	}
	armazenamento.gravados[chave] = caminhoOrigem
	return nil
}

type analisadorTeste struct {
	informacoes dominio.InformacoesVideo
	erro        error
	analisados  []string
}

func (analisador *analisadorTeste) Analisar(contexto context.Context, caminhoVideo string) (dominio.InformacoesVideo, error) {
	analisador.analisados = append(analisador.analisados, caminhoVideo)
	return analisador.informacoes, analisador.erro
}

type chamadaExtracao struct {
	caminhoVideo string
	informacoes  dominio.InformacoesVideo
	pastaFrames  string
	limiteFrames int
}

type extratorTeste struct {
	quantidadeFrames int
	erro             error
	chamadas         []chamadaExtracao
}

func (extrator *extratorTeste) ExtrairFrames(contexto context.Context, caminhoVideo string, informacoes dominio.InformacoesVideo, pastaFrames string, limiteFrames int) ([]string, error) {
	extrator.chamadas = append(extrator.chamadas, chamadaExtracao{caminhoVideo, informacoes, pastaFrames, limiteFrames})
	if extrator.erro != nil {
		return nil, extrator.erro
	}
	caminhosFrames := make([]string, extrator.quantidadeFrames)
	for indice := range caminhosFrames {
		caminhosFrames[indice] = fmt.Sprintf("%s/frame_%04d.png", pastaFrames, indice+1)
	}
	return caminhosFrames, nil
}

type compactadorTeste struct {
	erroCompactar     error
	framesCompactados []string
	zipsGerados       []string
	resumoExistente   ResumoZip
	existenteValido   bool
	zipsLidos         []string
}

func (compactador *compactadorTeste) Compactar(contexto context.Context, caminhosFrames []string, caminhoZip string) (ResumoZip, error) {
	if compactador.erroCompactar != nil {
		return ResumoZip{}, compactador.erroCompactar
	}
	compactador.framesCompactados, compactador.zipsGerados = caminhosFrames, append(compactador.zipsGerados, caminhoZip)
	return ResumoZip{QuantidadeFrames: len(caminhosFrames), TamanhoBytes: int64(len(caminhosFrames)) * 1000}, nil
}

func (compactador *compactadorTeste) LerResumoValido(contexto context.Context, caminhoZip string) (ResumoZip, bool) {
	compactador.zipsLidos = append(compactador.zipsLidos, caminhoZip)
	return compactador.resumoExistente, compactador.existenteValido
}

type areaTrabalhoTeste struct {
	erroCriar error
	criadas   int
	liberadas []string
	aoLiberar func()
}

const pastaTrabalhoTeste = "/trabalho/video-1"

func (areaTrabalho *areaTrabalhoTeste) CriarPasta() (string, error) {
	if areaTrabalho.erroCriar != nil {
		return "", areaTrabalho.erroCriar
	}
	areaTrabalho.criadas++
	return pastaTrabalhoTeste, nil
}

func (areaTrabalho *areaTrabalhoTeste) LiberarPasta(caminho string) {
	areaTrabalho.liberadas = append(areaTrabalho.liberadas, caminho)
	if areaTrabalho.aoLiberar != nil {
		areaTrabalho.aoLiberar()
	}
}

type inicioPublicado struct {
	identificadorVideo uuid.UUID
	tentativa          int
}

type falhaPublicada struct {
	identificadorVideo uuid.UUID
	motivo             error
	tentativa          int
}

type publicadorTeste struct {
	erroProcessando error
	erroProcessado  error
	erroFalhou      error
	processando     []inicioPublicado
	processados     []ResultadoProcessamento
	falhas          []falhaPublicada
}

func (publicador *publicadorTeste) PublicarProcessando(contexto context.Context, identificadorVideo uuid.UUID, tentativa int) error {
	if publicador.erroProcessando != nil {
		return publicador.erroProcessando
	}
	publicador.processando = append(publicador.processando, inicioPublicado{identificadorVideo, tentativa})
	return nil
}

func (publicador *publicadorTeste) PublicarProcessado(contexto context.Context, resultado ResultadoProcessamento) error {
	if publicador.erroProcessado != nil {
		return publicador.erroProcessado
	}
	publicador.processados = append(publicador.processados, resultado)
	return nil
}

func (publicador *publicadorTeste) PublicarFalhou(contexto context.Context, identificadorVideo uuid.UUID, motivo error, tentativa int) error {
	if publicador.erroFalhou != nil {
		return publicador.erroFalhou
	}
	publicador.falhas = append(publicador.falhas, falhaPublicada{identificadorVideo, motivo, tentativa})
	return nil
}
