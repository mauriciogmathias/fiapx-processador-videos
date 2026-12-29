<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0019 — Identificador `Ed25519` no cabeçalho do JWT

- **Status:** aceita em 14/12/2026
- **Atende:** RF06
- **Complementa:** [ADR 0007](0007-token-jwt-ed25519.md) e [ADR 0016](0016-controles-de-seguranca.md)

## Contexto

Os ADRs 0007 e 0016 definiam, até a revisão deles, que o token é assinado com Ed25519 e que o validador aceita só o algoritmo `EdDSA`. A RFC 9864, de outubro de 2025, marcou o identificador `EdDSA` como **obsoleto** (*deprecated*), porque ele não diz qual curva foi usada, e registrou o identificador `Ed25519` para substituí-lo em implementações novas.

## Decisão

O cabeçalho do token passa a ser `{"alg": "Ed25519", "typ": "JWT"}`, e o validador aceita **somente** `Ed25519`. A assinatura continua a mesma (`crypto/ed25519`); muda só o identificador.

## Alternativas consideradas

- **Manter `EdDSA`:** ainda funciona, mas contraria a recomendação atual para implementações novas.

## Consequências

- Como o JWT é escrito à mão, nenhuma biblioteca precisa suportar o identificador novo.
- O resto do ADR 0007 continua valendo: chave privada só na autenticação, validade de 60 minutos e sem refresh token.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
