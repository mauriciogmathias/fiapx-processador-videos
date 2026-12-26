// Package configuracao le as variaveis de ambiente de um servico e junta todos os problemas
// encontrados num unico erro, para quem sobe o servico corrigir tudo de uma vez.
package configuracao

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type LeitorVariaveis struct {
	errosEncontrados []error
}

func (leitor *LeitorVariaveis) LerTextoObrigatorio(nomeVariavel string) string {
	valor := os.Getenv(nomeVariavel)
	if valor == "" {
		leitor.errosEncontrados = append(leitor.errosEncontrados, fmt.Errorf("a variavel %s e obrigatoria", nomeVariavel))
	}
	return valor
}

func (leitor *LeitorVariaveis) LerTextoOuPadrao(nomeVariavel string, valorPadrao string) string {
	if valor := os.Getenv(nomeVariavel); valor != "" {
		return valor
	}
	return valorPadrao
}

// LerDuracaoOuPadrao aceita o formato de time.ParseDuration, como 60m ou 1h30m.
func (leitor *LeitorVariaveis) LerDuracaoOuPadrao(nomeVariavel string, valorPadrao time.Duration) time.Duration {
	valor := os.Getenv(nomeVariavel)
	if valor == "" {
		return valorPadrao
	}
	duracao, erro := time.ParseDuration(valor)
	if erro != nil || duracao <= 0 {
		leitor.errosEncontrados = append(leitor.errosEncontrados, fmt.Errorf("a variavel %s precisa ser uma duracao positiva, como 60m", nomeVariavel))
		return valorPadrao
	}
	return duracao
}

func (leitor *LeitorVariaveis) LerInteiroPositivoOuPadrao(nomeVariavel string, valorPadrao int64) int64 {
	valor := os.Getenv(nomeVariavel)
	if valor == "" {
		return valorPadrao
	}
	inteiro, erro := strconv.ParseInt(valor, 10, 64)
	if erro != nil || inteiro <= 0 {
		leitor.errosEncontrados = append(leitor.errosEncontrados, fmt.Errorf("a variavel %s precisa ser um inteiro positivo", nomeVariavel))
		return valorPadrao
	}
	return inteiro
}

// LerEnderecoHttpObrigatorio aceita so um endereco http ou https completo e o devolve sem a barra
// final, para quem monta um link so acrescentar o caminho.
func (leitor *LeitorVariaveis) LerEnderecoHttpObrigatorio(nomeVariavel string) string {
	if leitor.LerTextoObrigatorio(nomeVariavel) == "" {
		return ""
	}
	return leitor.LerEnderecoHttpOpcional(nomeVariavel)
}

// LerEnderecoHttpOpcional segue as regras de LerEnderecoHttpObrigatorio e devolve vazio para a variavel
// ausente.
func (leitor *LeitorVariaveis) LerEnderecoHttpOpcional(nomeVariavel string) string {
	endereco := os.Getenv(nomeVariavel)
	if endereco == "" {
		return ""
	}
	enderecoLido, erro := url.Parse(endereco)
	if erro != nil || (enderecoLido.Scheme != "http" && enderecoLido.Scheme != "https") || enderecoLido.Host == "" {
		leitor.RegistrarErro(fmt.Errorf("a variavel %s precisa ser um endereco http ou https completo", nomeVariavel))
	}
	return strings.TrimSuffix(endereco, "/")
}

func (leitor *LeitorVariaveis) RegistrarErro(erro error) {
	leitor.errosEncontrados = append(leitor.errosEncontrados, erro)
}

// Erro devolve nil se todas as variaveis estao corretas.
func (leitor *LeitorVariaveis) Erro() error {
	return errors.Join(leitor.errosEncontrados...)
}
