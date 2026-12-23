package casosdeuso

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"uuid"

	"github.com/mauriciogmathias/fiapx-processador-videos/backend/servicos/processador/internal/dominio"
)

var (
	// ErroFalhaPermanente: o broker aceitou o video.falhou, que leva o video a ERRO com o motivo;
	// repetir nao mudaria o resultado, entao o pedido esta concluido.
	ErroFalhaPermanente = errors.New("falha permanente no processamento do video")
	// ErroVideoOriginalAusente: o original sumiu e nenhum zip existe. Repetir nao adianta; a
	// mensagem descartada chega as mortas, e o servico de videos marca ERRO com
	// FALHA_PROCESSAMENTO.
	ErroVideoOriginalAusente = errors.New("o video original nao existe no armazenamento")
)

// errosPermanentes do dominio viram video.falhou com o codigo correspondente.
var errosPermanentes = []error{dominio.ErroVideoIlegivel, dominio.ErroFormatoNaoPermitido, dominio.ErroDuracaoExcedida}

// Nomes dentro da pasta de trabalho de cada video; nada vem do usuario.
const (
	nomeArquivoVideo = "video"
	nomePastaFrames  = "frames"
	nomeArquivoZip   = "frames.zip"
)

type PedidoProcessamento struct {
	IdentificadorVideo uuid.UUID
	ChaveObjetoVideo   string
	Tentativa          int
}

type DependenciasProcessamento struct {
	Armazenamento ArmazenamentoObjetos
	Analisador    AnalisadorVideo
	Extrator      ExtratorFrames
	Compactador   CompactadorFrames
	AreaTrabalho  AreaTrabalho
	Publicador    PublicadorEventos
}

type ProcessarVideo struct {
	dependencias DependenciasProcessamento
	limites      dominio.LimitesProcessamento
}

func NovoProcessarVideo(dependencias DependenciasProcessamento, limites dominio.LimitesProcessamento) *ProcessarVideo {
	return &ProcessarVideo{dependencias: dependencias, limites: limites}
}

// Executar devolve nil quando o video.processado foi aceito pelo broker. Qualquer erro que nao
// seja ErroFalhaPermanente nem ErroVideoOriginalAusente e temporario, e a mensagem e repetida.
func (processarVideo *ProcessarVideo) Executar(contexto context.Context, pedido PedidoProcessamento) error {
	dependencias := processarVideo.dependencias
	if erro := dependencias.Publicador.PublicarProcessando(contexto, pedido.IdentificadorVideo, pedido.Tentativa); erro != nil {
		return fmt.Errorf("publicar o inicio do processamento: %w", erro)
	}
	pasta, erro := dependencias.AreaTrabalho.CriarPasta()
	if erro != nil {
		return fmt.Errorf("criar a pasta de trabalho: %w", erro)
	}
	defer dependencias.AreaTrabalho.LiberarPasta(pasta)

	resultado, erro := processarVideo.obterResultado(contexto, pedido, pasta)
	if erro != nil {
		return processarVideo.tratarFalha(contexto, pedido, erro)
	}
	if erro := dependencias.Publicador.PublicarProcessado(contexto, resultado); erro != nil {
		return fmt.Errorf("publicar o resultado: %w", erro)
	}
	return nil
}

func (processarVideo *ProcessarVideo) obterResultado(contexto context.Context, pedido PedidoProcessamento, pasta string) (ResultadoProcessamento, error) {
	chaveZip := dominio.MontarChaveObjetoZip(pedido.IdentificadorVideo)
	caminhoZip := filepath.Join(pasta, nomeArquivoZip)
	resumo, encontrado, erro := processarVideo.recuperarZipExistente(contexto, chaveZip, caminhoZip)
	if erro != nil {
		return ResultadoProcessamento{}, erro
	}
	if !encontrado {
		if resumo, erro = processarVideo.gerarZip(contexto, pedido, pasta, caminhoZip); erro != nil {
			return ResultadoProcessamento{}, erro
		}
		if erro := processarVideo.dependencias.Armazenamento.GravarArquivo(contexto, chaveZip, caminhoZip); erro != nil {
			return ResultadoProcessamento{}, fmt.Errorf("gravar o zip: %w", erro)
		}
	}
	return ResultadoProcessamento{
		IdentificadorVideo: pedido.IdentificadorVideo,
		ChaveObjetoZip:     chaveZip,
		Resumo:             resumo,
		Tentativa:          pedido.Tentativa,
	}, nil
}

// recuperarZipExistente faz a idempotencia do processador (RF05): se uma tentativa
// anterior gravou o zip e so a publicacao falhou, o resultado e republicado sem refazer o trabalho.
// Isso cobre tambem o original ja apagado pelo servico de videos depois da conclusao.
func (processarVideo *ProcessarVideo) recuperarZipExistente(contexto context.Context, chaveZip string, caminhoZip string) (ResumoZip, bool, error) {
	erro := processarVideo.dependencias.Armazenamento.BaixarParaArquivo(contexto, chaveZip, caminhoZip)
	if errors.Is(erro, ErroObjetoInexistente) {
		return ResumoZip{}, false, nil
	}
	if erro != nil {
		return ResumoZip{}, false, fmt.Errorf("baixar o zip existente: %w", erro)
	}
	resumo, valido := processarVideo.dependencias.Compactador.LerResumoValido(contexto, caminhoZip)
	return resumo, valido, nil
}

func (processarVideo *ProcessarVideo) gerarZip(contexto context.Context, pedido PedidoProcessamento, pasta string, caminhoZip string) (ResumoZip, error) {
	dependencias, limites := processarVideo.dependencias, processarVideo.limites
	caminhoVideo := filepath.Join(pasta, nomeArquivoVideo)
	erro := dependencias.Armazenamento.BaixarParaArquivo(contexto, pedido.ChaveObjetoVideo, caminhoVideo)
	if errors.Is(erro, ErroObjetoInexistente) {
		return ResumoZip{}, fmt.Errorf("%w: %s", ErroVideoOriginalAusente, pedido.ChaveObjetoVideo)
	}
	if erro != nil {
		return ResumoZip{}, fmt.Errorf("baixar o video original: %w", erro)
	}
	informacoes, erro := dependencias.Analisador.Analisar(contexto, caminhoVideo)
	if erro != nil {
		return ResumoZip{}, fmt.Errorf("analisar o video: %w", erro)
	}
	if erro := limites.VerificarVideo(informacoes); erro != nil {
		return ResumoZip{}, erro
	}
	// Um frame alem do maximo basta para saber que a duracao passou do limite.
	caminhosFrames, erro := dependencias.Extrator.ExtrairFrames(contexto, caminhoVideo, informacoes,
		filepath.Join(pasta, nomePastaFrames), limites.QuantidadeMaximaFrames()+1)
	if erro != nil {
		return ResumoZip{}, fmt.Errorf("extrair os frames: %w", erro)
	}
	if erro := limites.VerificarQuantidadeFrames(len(caminhosFrames)); erro != nil {
		return ResumoZip{}, erro
	}
	resumo, erro := dependencias.Compactador.Compactar(contexto, caminhosFrames, caminhoZip)
	if erro != nil {
		return ResumoZip{}, fmt.Errorf("gerar o zip: %w", erro)
	}
	return resumo, nil
}

// tratarFalha publica o video.falhou das falhas permanentes; as demais voltam como estao, para a
// mensagem ser repetida. Se a publicacao falhar, o erro devolvido e temporario: a nova tentativa
// chega de novo a mesma falha e publica.
func (processarVideo *ProcessarVideo) tratarFalha(contexto context.Context, pedido PedidoProcessamento, erro error) error {
	motivo, permanente := identificarFalhaPermanente(erro)
	if !permanente {
		return erro
	}
	if erroPublicacao := processarVideo.dependencias.Publicador.PublicarFalhou(contexto, pedido.IdentificadorVideo, motivo, pedido.Tentativa); erroPublicacao != nil {
		return fmt.Errorf("publicar a falha permanente (%v): %w", erro, erroPublicacao)
	}
	return fmt.Errorf("%w: %w", ErroFalhaPermanente, erro)
}

func identificarFalhaPermanente(erro error) (error, bool) {
	for _, erroPermanente := range errosPermanentes {
		if errors.Is(erro, erroPermanente) {
			return erroPermanente, true
		}
	}
	return nil, false
}
