package tokenacesso

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
)

// As chaves trafegam em variaveis de ambiente como base64 do DER padrao (PKCS #8 para a
// privada e PKIX para a publica): o mesmo formato que o openssl e outras ferramentas leem.

func CodificarChavePrivada(chavePrivada ed25519.PrivateKey) (string, error) {
	chaveDer, erro := x509.MarshalPKCS8PrivateKey(chavePrivada)
	if erro != nil {
		return "", fmt.Errorf("codificar chave privada: %w", erro)
	}
	return base64.StdEncoding.EncodeToString(chaveDer), nil
}

func CodificarChavePublica(chavePublica ed25519.PublicKey) (string, error) {
	chaveDer, erro := x509.MarshalPKIXPublicKey(chavePublica)
	if erro != nil {
		return "", fmt.Errorf("codificar chave publica: %w", erro)
	}
	return base64.StdEncoding.EncodeToString(chaveDer), nil
}

func DecodificarChavePrivada(chaveCodificada string) (ed25519.PrivateKey, error) {
	chaveDer, erro := base64.StdEncoding.DecodeString(chaveCodificada)
	if erro != nil {
		return nil, fmt.Errorf("decodificar base64 da chave privada: %w", erro)
	}
	chaveLida, erro := x509.ParsePKCS8PrivateKey(chaveDer)
	if erro != nil {
		return nil, fmt.Errorf("ler chave privada PKCS #8: %w", erro)
	}
	chavePrivada, ehEd25519 := chaveLida.(ed25519.PrivateKey)
	if !ehEd25519 {
		return nil, errors.New("a chave privada nao e Ed25519")
	}
	return chavePrivada, nil
}

func DecodificarChavePublica(chaveCodificada string) (ed25519.PublicKey, error) {
	chaveDer, erro := base64.StdEncoding.DecodeString(chaveCodificada)
	if erro != nil {
		return nil, fmt.Errorf("decodificar base64 da chave publica: %w", erro)
	}
	chaveLida, erro := x509.ParsePKIXPublicKey(chaveDer)
	if erro != nil {
		return nil, fmt.Errorf("ler chave publica PKIX: %w", erro)
	}
	chavePublica, ehEd25519 := chaveLida.(ed25519.PublicKey)
	if !ehEd25519 {
		return nil, errors.New("a chave publica nao e Ed25519")
	}
	return chavePublica, nil
}
