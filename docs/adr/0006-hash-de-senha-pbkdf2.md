<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0006 — Senha com PBKDF2-HMAC-SHA256

- **Status:** aceita em 14/12/2026
- **Atende:** RF06, RL02

## Contexto

O sistema precisa ser protegido por usuário e senha. A senha nunca pode ser guardada em texto puro, e o hash precisa ser lento o bastante para dificultar ataques de força bruta.

## Decisão

**PBKDF2-HMAC-SHA256** com `crypto/pbkdf2` (biblioteca padrão desde o Go 1.24), 600.000 iterações (recomendação da OWASP), salt aleatório de 16 bytes por usuário e comparação em tempo constante (`crypto/subtle`). O algoritmo, as iterações e o salt ficam gravados junto do hash.

## Alternativas consideradas

- **Argon2id:** mais resistente a ataques com GPU, mas exige o módulo `golang.org/x/crypto`, fora da biblioteca padrão.
- **bcrypt:** também fora da biblioteca padrão e limita a senha a 72 bytes.

## Consequências

- Nenhuma dependência externa para a parte mais sensível do sistema.
- Como os parâmetros ficam junto do hash, dá para aumentar as iterações ou trocar o algoritmo no futuro sem invalidar as senhas existentes.
- Cada login custa cerca de 60 ms de CPU (medido num Mac Apple Silicon), o que é intencional: torna a força bruta cara.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
