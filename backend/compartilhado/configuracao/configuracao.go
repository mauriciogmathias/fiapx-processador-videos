// Package configuracao le as variaveis de ambiente de um servico e junta todos os problemas
// encontrados num unico erro, para quem sobe o servico corrigir tudo de uma vez.
package configuracao

import (
	"errors"
	"fmt"
	"os"
	"strconv"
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

func (leitor *LeitorVariaveis) RegistrarErro(erro error) {
	leitor.errosEncontrados = append(leitor.errosEncontrados, erro)
}

// Erro devolve nil se todas as variaveis estao corretas.
func (leitor *LeitorVariaveis) Erro() error {
	return errors.Join(leitor.errosEncontrados...)
}
