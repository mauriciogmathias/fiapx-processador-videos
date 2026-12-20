// Package hashsenha implementa o hash de senha do ADR 0006 com PBKDF2-HMAC-SHA256 da
// biblioteca padrao. Os parametros ficam gravados junto do hash, no formato
// pbkdf2-sha256$<iteracoes>$<salt em base64>$<hash em base64>, para que trocar o numero de
// iteracoes no futuro nao invalide as senhas ja cadastradas.
package hashsenha

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	// IteracoesRecomendadas segue a recomendacao da OWASP para PBKDF2-HMAC-SHA256.
	IteracoesRecomendadas  = 600_000
	tamanhoSaltBytes       = 16
	tamanhoHashBytes       = sha256.Size
	identificadorAlgoritmo = "pbkdf2-sha256"
	separadorPartes        = "$"
	quantidadePartesHash   = 4
)

var ErroHashMalformado = errors.New("hash de senha em formato desconhecido")

var codificacaoBase64 = base64.RawStdEncoding

type ServicoSenhasPbkdf2 struct {
	iteracoes int
}

// NovoServicoSenhasPbkdf2 recebe as iteracoes dos hashes novos: em producao,
// IteracoesRecomendadas; nos testes, um valor baixo para nao deixa-los lentos.
func NovoServicoSenhasPbkdf2(iteracoes int) *ServicoSenhasPbkdf2 {
	return &ServicoSenhasPbkdf2{iteracoes: iteracoes}
}

func (servicoSenhas *ServicoSenhasPbkdf2) GerarHash(senha string) (string, error) {
	salt := make([]byte, tamanhoSaltBytes)
	if _, erro := rand.Read(salt); erro != nil {
		return "", fmt.Errorf("gerar salt: %w", erro)
	}
	hashCalculado, erro := pbkdf2.Key(sha256.New, senha, salt, servicoSenhas.iteracoes, tamanhoHashBytes)
	if erro != nil {
		return "", fmt.Errorf("calcular PBKDF2: %w", erro)
	}
	return strings.Join([]string{
		identificadorAlgoritmo,
		strconv.Itoa(servicoSenhas.iteracoes),
		codificacaoBase64.EncodeToString(salt),
		codificacaoBase64.EncodeToString(hashCalculado),
	}, separadorPartes), nil
}

// VerificarSenha recalcula o hash com os parametros gravados e compara em tempo constante.
func (servicoSenhas *ServicoSenhasPbkdf2) VerificarSenha(senha string, hashSenha string) (bool, error) {
	iteracoes, salt, hashEsperado, erro := lerHashGravado(hashSenha)
	if erro != nil {
		return false, erro
	}
	hashCalculado, erro := pbkdf2.Key(sha256.New, senha, salt, iteracoes, len(hashEsperado))
	if erro != nil {
		return false, fmt.Errorf("calcular PBKDF2: %w", erro)
	}
	return subtle.ConstantTimeCompare(hashCalculado, hashEsperado) == 1, nil
}

func lerHashGravado(hashSenha string) (iteracoes int, salt []byte, hashEsperado []byte, erro error) {
	partes := strings.Split(hashSenha, separadorPartes)
	if len(partes) != quantidadePartesHash || partes[0] != identificadorAlgoritmo {
		return 0, nil, nil, ErroHashMalformado
	}
	iteracoes, erro = strconv.Atoi(partes[1])
	if erro != nil || iteracoes < 1 {
		return 0, nil, nil, ErroHashMalformado
	}
	salt, erro = codificacaoBase64.DecodeString(partes[2])
	if erro != nil || len(salt) == 0 {
		return 0, nil, nil, ErroHashMalformado
	}
	hashEsperado, erro = codificacaoBase64.DecodeString(partes[3])
	if erro != nil || len(hashEsperado) == 0 {
		return 0, nil, nil, ErroHashMalformado
	}
	return iteracoes, salt, hashEsperado, nil
}
