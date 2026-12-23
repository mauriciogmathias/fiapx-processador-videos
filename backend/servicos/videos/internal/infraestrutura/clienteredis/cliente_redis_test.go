package clienteredis

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const tempoMaximoTeste = time.Second

// servidorRoteirizado responde, a cada comando recebido, a proxima resposta do roteiro, e
// guarda os comandos e quantas conexoes foram abertas.
type servidorRoteirizado struct {
	ouvinte            net.Listener
	trava              sync.Mutex
	respostas          []string
	comandosRecebidos  [][]string
	quantidadeConexoes int
}

func iniciarServidorRoteirizado(t *testing.T, respostas ...string) *servidorRoteirizado {
	t.Helper()
	ouvinte, erro := net.Listen("tcp", "127.0.0.1:0")
	if erro != nil {
		t.Fatalf("ouvir: %v", erro)
	}
	servidor := &servidorRoteirizado{ouvinte: ouvinte, respostas: respostas}
	t.Cleanup(func() {
		if erro := ouvinte.Close(); erro != nil {
			t.Errorf("fechar ouvinte: %v", erro)
		}
	})
	go servidor.aceitarConexoes()
	return servidor
}

func (servidor *servidorRoteirizado) aceitarConexoes() {
	for {
		conexao, erro := servidor.ouvinte.Accept()
		if erro != nil {
			return
		}
		servidor.trava.Lock()
		servidor.quantidadeConexoes++
		servidor.trava.Unlock()
		go servidor.atender(conexao)
	}
}

func (servidor *servidorRoteirizado) atender(conexao net.Conn) {
	// A goroutine pode terminar depois do teste; o erro do Close nao tem onde ser reportado.
	defer func() { _ = conexao.Close() }()
	leitor := bufio.NewReader(conexao)
	for {
		comando, erro := lerComandoRecebido(leitor)
		if erro != nil {
			return
		}
		servidor.trava.Lock()
		servidor.comandosRecebidos = append(servidor.comandosRecebidos, comando)
		resposta := servidor.respostas[0]
		servidor.respostas = servidor.respostas[1:]
		servidor.trava.Unlock()
		if _, erro := io.WriteString(conexao, resposta); erro != nil {
			return
		}
	}
}

func lerComandoRecebido(leitor *bufio.Reader) ([]string, error) {
	cabecalho, erro := leitor.ReadString('\n')
	if erro != nil {
		return nil, erro
	}
	quantidade, erro := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(cabecalho, "*"), "\r\n"))
	if erro != nil {
		return nil, erro
	}
	argumentos := make([]string, quantidade)
	for indice := range argumentos {
		linhaTamanho, erro := leitor.ReadString('\n')
		if erro != nil {
			return nil, erro
		}
		tamanho, erro := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(linhaTamanho, "$"), "\r\n"))
		if erro != nil {
			return nil, erro
		}
		argumento := make([]byte, tamanho+2)
		if _, erro := io.ReadFull(leitor, argumento); erro != nil {
			return nil, erro
		}
		argumentos[indice] = string(argumento[:tamanho])
	}
	return argumentos, nil
}

func (servidor *servidorRoteirizado) novoCliente(senha string) *Cliente {
	return NovoCliente(Configuracao{Endereco: servidor.ouvinte.Addr().String(), Senha: senha, TempoMaximo: tempoMaximoTeste, MaximoConexoes: 2})
}

func (servidor *servidorRoteirizado) comandos() [][]string {
	servidor.trava.Lock()
	defer servidor.trava.Unlock()
	return servidor.comandosRecebidos
}

func (servidor *servidorRoteirizado) conexoesAbertas() int {
	servidor.trava.Lock()
	defer servidor.trava.Unlock()
	return servidor.quantidadeConexoes
}

func TestClienteRedisProtocolo(t *testing.T) {
	contexto := context.Background()

	t.Run("deve autenticar na conexao nova e reaproveita-la nos comandos seguintes", func(t *testing.T) {
		servidor := iniciarServidorRoteirizado(t, "+OK\r\n", "+OK\r\n", "$5\r\nvalor\r\n")
		cliente := servidor.novoCliente("segredo")
		if erro := cliente.Gravar(contexto, "chave", []byte("valor"), time.Minute); erro != nil {
			t.Fatalf("gravar: %v", erro)
		}
		valor, encontrado, erro := cliente.Ler(contexto, "chave")
		if erro != nil || !encontrado || string(valor) != "valor" {
			t.Fatalf("valor=%q encontrado=%v erro=%v", valor, encontrado, erro)
		}
		esperado := "[[AUTH segredo] [SET chave valor EX 60] [GET chave]]"
		if obtido := formatarComandos(servidor.comandos()); obtido != esperado || servidor.conexoesAbertas() != 1 {
			t.Fatalf("comandos %s em %d conexoes", obtido, servidor.conexoesAbertas())
		}
	})

	t.Run("deve informar a chave inexistente sem erro", func(t *testing.T) {
		servidor := iniciarServidorRoteirizado(t, "$-1\r\n")
		_, encontrado, erro := servidor.novoCliente("").Ler(contexto, "chave")
		if erro != nil || encontrado {
			t.Fatalf("encontrado=%v erro=%v", encontrado, erro)
		}
	})

	t.Run("deve ler um valor com quebras de linha dentro", func(t *testing.T) {
		servidor := iniciarServidorRoteirizado(t, "$4\r\na\r\nb\r\n")
		valor, _, erro := servidor.novoCliente("").Ler(contexto, "chave")
		if erro != nil || string(valor) != "a\r\nb" {
			t.Fatalf("valor=%q erro=%v", valor, erro)
		}
	})

	t.Run("deve incrementar a chave e devolver o novo valor", func(t *testing.T) {
		servidor := iniciarServidorRoteirizado(t, ":7\r\n")
		valor, erro := servidor.novoCliente("").Incrementar(contexto, "chave")
		if erro != nil || valor != 7 || formatarComandos(servidor.comandos()) != "[[INCR chave]]" {
			t.Fatalf("valor=%d erro=%v comandos=%v", valor, erro, servidor.comandos())
		}
	})

	t.Run("deve devolver a recusa do redis e descartar a conexao", func(t *testing.T) {
		servidor := iniciarServidorRoteirizado(t, "-WRONGTYPE valor errado\r\n", ":0\r\n")
		cliente := servidor.novoCliente("")
		if _, _, erro := cliente.Ler(contexto, "chave"); erro == nil || !strings.Contains(erro.Error(), "WRONGTYPE") {
			t.Fatalf("esperava a recusa do redis, recebeu %v", erro)
		}
		if _, erro := cliente.Incrementar(contexto, "chave"); erro != nil || servidor.conexoesAbertas() != 2 {
			t.Fatalf("esperava uma conexao nova depois do erro: erro=%v conexoes=%d", erro, servidor.conexoesAbertas())
		}
	})

	t.Run("deve recusar a senha errada", func(t *testing.T) {
		servidor := iniciarServidorRoteirizado(t, "-WRONGPASS invalid username-password pair\r\n")
		if _, erro := servidor.novoCliente("errada").Incrementar(contexto, "chave"); erro == nil || !strings.Contains(erro.Error(), "autenticar") {
			t.Fatalf("esperava a falha de autenticacao, recebeu %v", erro)
		}
	})

	casosMalformados := []struct{ nome, resposta string }{
		{"deve recusar a resposta de tipo inesperado na leitura", ":1\r\n"},
		{"deve recusar o tamanho invalido", "$abc\r\n"},
		{"deve recusar o tamanho negativo diferente do nulo", "$-2\r\n"},
		{"deve recusar o texto sem final de linha", "$2\r\nabcd"},
		{"deve recusar a linha sem final de linha correto", "$2\n"},
	}
	for _, caso := range casosMalformados {
		t.Run(caso.nome, func(t *testing.T) {
			servidor := iniciarServidorRoteirizado(t, caso.resposta)
			if _, _, erro := servidor.novoCliente("").Ler(contexto, "chave"); !errors.Is(erro, ErroRespostaInesperada) {
				t.Fatalf("esperava ErroRespostaInesperada, recebeu %v", erro)
			}
		})
	}

	t.Run("deve recusar a confirmacao diferente de OK e o inteiro no lugar errado", func(t *testing.T) {
		servidor := iniciarServidorRoteirizado(t, "+QUEUED\r\n", "+OK\r\n")
		cliente := servidor.novoCliente("")
		if erro := cliente.Gravar(contexto, "chave", []byte("valor"), time.Minute); !errors.Is(erro, ErroRespostaInesperada) {
			t.Fatalf("esperava ErroRespostaInesperada na gravacao, recebeu %v", erro)
		}
		if _, erro := cliente.Incrementar(contexto, "chave"); !errors.Is(erro, ErroRespostaInesperada) {
			t.Fatalf("esperava ErroRespostaInesperada na exclusao, recebeu %v", erro)
		}
	})

	t.Run("deve desistir no tempo maximo quando o redis nao responde", func(t *testing.T) {
		ouvinte, erro := net.Listen("tcp", "127.0.0.1:0")
		if erro != nil {
			t.Fatal(erro)
		}
		t.Cleanup(func() {
			if erro := ouvinte.Close(); erro != nil {
				t.Errorf("fechar ouvinte: %v", erro)
			}
		})
		cliente := NovoCliente(Configuracao{Endereco: ouvinte.Addr().String(), TempoMaximo: 50 * time.Millisecond, MaximoConexoes: 1})
		inicio := time.Now()
		if _, _, erro := cliente.Ler(contexto, "chave"); erro == nil || time.Since(inicio) > tempoMaximoTeste {
			t.Fatalf("esperava desistir rapido: erro=%v tempo=%v", erro, time.Since(inicio))
		}
	})

	t.Run("deve falhar rapido quando nao ha redis no endereco", func(t *testing.T) {
		cliente := NovoCliente(Configuracao{Endereco: "127.0.0.1:1", TempoMaximo: tempoMaximoTeste, MaximoConexoes: 1})
		if _, erro := cliente.Incrementar(contexto, "chave"); erro == nil || !strings.Contains(erro.Error(), "conectar ao redis") {
			t.Fatalf("esperava a falha de conexao, recebeu %v", erro)
		}
	})

	t.Run("deve respeitar o cancelamento enquanto espera uma vaga", func(t *testing.T) {
		cliente := NovoCliente(Configuracao{Endereco: "127.0.0.1:1", TempoMaximo: tempoMaximoTeste, MaximoConexoes: 1})
		cliente.vagas <- struct{}{}
		contextoCancelado, cancelar := context.WithCancel(contexto)
		cancelar()
		if _, erro := cliente.Incrementar(contextoCancelado, "chave"); !errors.Is(erro, context.Canceled) {
			t.Fatalf("esperava context.Canceled, recebeu %v", erro)
		}
	})

	t.Run("deve fechar as conexoes ociosas", func(t *testing.T) {
		servidor := iniciarServidorRoteirizado(t, ":1\r\n")
		cliente := servidor.novoCliente("")
		if _, erro := cliente.Incrementar(contexto, "chave"); erro != nil {
			t.Fatal(erro)
		}
		if erro := cliente.Fechar(); erro != nil || len(cliente.conexoesOcio) != 0 {
			t.Fatalf("erro=%v ociosas=%d", erro, len(cliente.conexoesOcio))
		}
	})
}

func formatarComandos(comandos [][]string) string {
	partes := make([]string, len(comandos))
	for indice, comando := range comandos {
		partes[indice] = "[" + strings.Join(comando, " ") + "]"
	}
	return "[" + strings.Join(partes, " ") + "]"
}
