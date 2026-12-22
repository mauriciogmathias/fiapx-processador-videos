// Package clienteredis e um cliente minimo do Redis, escrito a mao (decisao da secao 8.4 da
// analise): so os comandos que o cache da listagem usa, no protocolo RESP2, que e texto simples.
package clienteredis

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const finalLinha = "\r\n"

// Marcadores do primeiro byte de cada resposta do RESP2.
const (
	marcadorTextoSimples = '+'
	marcadorErro         = '-'
	marcadorInteiro      = ':'
	marcadorTextoBinario = '$'
)

// tamanhoTextoNulo e o comprimento que o RESP2 usa para "chave inexistente".
const tamanhoTextoNulo = -1

var ErroRespostaInesperada = errors.New("resposta inesperada do redis")

type Configuracao struct {
	Endereco string
	Senha    string
	// TempoMaximo vale para conectar e para cada comando: o cache e opcional, e um Redis lento
	// nao pode atrasar a listagem.
	TempoMaximo    time.Duration
	MaximoConexoes int
}

// Cliente abre no maximo MaximoConexoes conexoes e reaproveita as que terminam o comando sem
// erro. Conexao com erro e descartada, porque o que sobrou dela no fluxo nao e confiavel.
type Cliente struct {
	configuracao Configuracao
	// vagas limita as conexoes abertas; com o mesmo tamanho, conexoesOcio sempre tem lugar
	// para a conexao devolvida.
	vagas        chan struct{}
	conexoesOcio chan *conexaoRedis
	discador     net.Dialer
}

type conexaoRedis struct {
	conexao net.Conn
	leitor  *bufio.Reader
}

func NovoCliente(configuracao Configuracao) *Cliente {
	return &Cliente{
		configuracao: configuracao,
		vagas:        make(chan struct{}, configuracao.MaximoConexoes),
		conexoesOcio: make(chan *conexaoRedis, configuracao.MaximoConexoes),
		discador:     net.Dialer{Timeout: configuracao.TempoMaximo},
	}
}

// Ler devolve encontrado igual a false quando a chave nao existe.
func (cliente *Cliente) Ler(contexto context.Context, chave string) (valor []byte, encontrado bool, erro error) {
	erro = cliente.executar(contexto, func(conexao *conexaoRedis) error {
		valor, encontrado, erro = conexao.enviarELerTexto("GET", chave)
		return erro
	})
	return valor, encontrado, erro
}

func (cliente *Cliente) Gravar(contexto context.Context, chave string, valor []byte, validade time.Duration) error {
	return cliente.executar(contexto, func(conexao *conexaoRedis) error {
		return conexao.enviarEConfirmar("SET", chave, string(valor), "EX", strconv.FormatInt(int64(validade/time.Second), 10))
	})
}

// Incrementar soma 1 ao numero guardado na chave, que comeca em 0, e devolve o novo valor.
func (cliente *Cliente) Incrementar(contexto context.Context, chave string) (valor int64, erro error) {
	erro = cliente.executar(contexto, func(conexao *conexaoRedis) error {
		valor, erro = conexao.enviarELerInteiro("INCR", chave)
		return erro
	})
	return valor, erro
}

func (cliente *Cliente) executar(contexto context.Context, comando func(conexao *conexaoRedis) error) error {
	select {
	case cliente.vagas <- struct{}{}:
	case <-contexto.Done():
		return fmt.Errorf("aguardar conexao com o redis: %w", contexto.Err())
	}
	defer func() { <-cliente.vagas }()
	conexao, erro := cliente.obterConexao(contexto)
	if erro != nil {
		return fmt.Errorf("conectar ao redis: %w", erro)
	}
	if erro := conexao.conexao.SetDeadline(cliente.calcularPrazo(contexto)); erro != nil {
		return errors.Join(fmt.Errorf("definir o prazo do comando: %w", erro), conexao.conexao.Close())
	}
	if erro := comando(conexao); erro != nil {
		return errors.Join(fmt.Errorf("comando no redis: %w", erro), conexao.conexao.Close())
	}
	cliente.conexoesOcio <- conexao
	return nil
}

func (cliente *Cliente) calcularPrazo(contexto context.Context) time.Time {
	prazo := time.Now().Add(cliente.configuracao.TempoMaximo)
	if prazoContexto, definido := contexto.Deadline(); definido && prazoContexto.Before(prazo) {
		return prazoContexto
	}
	return prazo
}

func (cliente *Cliente) obterConexao(contexto context.Context) (*conexaoRedis, error) {
	select {
	case conexao := <-cliente.conexoesOcio:
		return conexao, nil
	default:
		return cliente.abrirConexao(contexto)
	}
}

func (cliente *Cliente) abrirConexao(contexto context.Context) (*conexaoRedis, error) {
	conexaoRede, erro := cliente.discador.DialContext(contexto, "tcp", cliente.configuracao.Endereco)
	if erro != nil {
		return nil, erro
	}
	conexao := &conexaoRedis{conexao: conexaoRede, leitor: bufio.NewReader(conexaoRede)}
	if cliente.configuracao.Senha == "" {
		return conexao, nil
	}
	if erro := conexaoRede.SetDeadline(cliente.calcularPrazo(contexto)); erro != nil {
		return nil, errors.Join(erro, conexaoRede.Close())
	}
	if erro := conexao.enviarEConfirmar("AUTH", cliente.configuracao.Senha); erro != nil {
		// A mensagem do Redis nao repete a senha; o erro pode ir para o log.
		return nil, errors.Join(fmt.Errorf("autenticar: %w", erro), conexaoRede.Close())
	}
	return conexao, nil
}

// Fechar encerra as conexoes ociosas.
func (cliente *Cliente) Fechar() error {
	var errosFechamento []error
	for {
		select {
		case conexao := <-cliente.conexoesOcio:
			errosFechamento = append(errosFechamento, conexao.conexao.Close())
		default:
			return errors.Join(errosFechamento...)
		}
	}
}

func (conexao *conexaoRedis) enviar(argumentos ...string) error {
	var comando strings.Builder
	comando.WriteString("*" + strconv.Itoa(len(argumentos)) + finalLinha)
	for _, argumento := range argumentos {
		comando.WriteString(string(marcadorTextoBinario) + strconv.Itoa(len(argumento)) + finalLinha + argumento + finalLinha)
	}
	_, erro := io.WriteString(conexao.conexao, comando.String())
	return erro
}

func (conexao *conexaoRedis) enviarEConfirmar(argumentos ...string) error {
	if erro := conexao.enviar(argumentos...); erro != nil {
		return erro
	}
	marcador, conteudo, erro := conexao.lerLinhaResposta()
	if erro != nil {
		return erro
	}
	if marcador != marcadorTextoSimples || conteudo != "OK" {
		return fmt.Errorf("%w: %c%s", ErroRespostaInesperada, marcador, conteudo)
	}
	return nil
}

func (conexao *conexaoRedis) enviarELerInteiro(argumentos ...string) (int64, error) {
	if erro := conexao.enviar(argumentos...); erro != nil {
		return 0, erro
	}
	marcador, conteudo, erro := conexao.lerLinhaResposta()
	if erro != nil {
		return 0, erro
	}
	if marcador != marcadorInteiro {
		return 0, fmt.Errorf("%w: %c%s", ErroRespostaInesperada, marcador, conteudo)
	}
	return strconv.ParseInt(conteudo, 10, 64)
}

func (conexao *conexaoRedis) enviarELerTexto(argumentos ...string) ([]byte, bool, error) {
	if erro := conexao.enviar(argumentos...); erro != nil {
		return nil, false, erro
	}
	marcador, conteudo, erro := conexao.lerLinhaResposta()
	if erro != nil {
		return nil, false, erro
	}
	if marcador != marcadorTextoBinario {
		return nil, false, fmt.Errorf("%w: %c%s", ErroRespostaInesperada, marcador, conteudo)
	}
	tamanho, erro := strconv.Atoi(conteudo)
	if erro != nil || tamanho < tamanhoTextoNulo {
		return nil, false, fmt.Errorf("%w: tamanho %q", ErroRespostaInesperada, conteudo)
	}
	if tamanho == tamanhoTextoNulo {
		return nil, false, nil
	}
	valor := make([]byte, tamanho+len(finalLinha))
	if _, erro := io.ReadFull(conexao.leitor, valor); erro != nil {
		return nil, false, erro
	}
	if string(valor[tamanho:]) != finalLinha {
		return nil, false, fmt.Errorf("%w: texto sem final de linha", ErroRespostaInesperada)
	}
	return valor[:tamanho], true, nil
}

// lerLinhaResposta separa o marcador do conteudo; a resposta de erro do Redis vira erro aqui.
func (conexao *conexaoRedis) lerLinhaResposta() (byte, string, error) {
	linha, erro := conexao.leitor.ReadString('\n')
	if erro != nil {
		return 0, "", erro
	}
	linha, terminaCerto := strings.CutSuffix(linha, finalLinha)
	if !terminaCerto || linha == "" {
		return 0, "", fmt.Errorf("%w: linha %q", ErroRespostaInesperada, linha)
	}
	if linha[0] == marcadorErro {
		return 0, "", fmt.Errorf("o redis recusou o comando: %s", linha[1:])
	}
	return linha[0], linha[1:], nil
}
