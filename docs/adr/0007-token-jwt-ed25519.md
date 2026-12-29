<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0007 — Token JWT assinado com Ed25519

- **Status:** aceita em 14/12/2026; revisada em 28/12/2026, com o identificador `Ed25519`
- **Complementada por:** [ADR 0019](0019-identificador-ed25519-no-jwt.md), que troca o identificador `EdDSA` por `Ed25519`
- **Atende:** RF06, RL02, RL03

## Contexto

Depois do login, cada requisição precisa provar quem é o usuário. Como o nginx gratuito não valida tokens ([ADR 0008](0008-nginx-como-proxy-reverso.md)), cada serviço valida o próprio token. O algoritmo de assinatura define quem consegue emitir tokens.

## Decisão

Token JWT assinado com **Ed25519** (`crypto/ed25519`, biblioteca padrão):

- só o serviço de autenticação tem a chave privada; os outros validam com a chave pública;
- o validador aceita **somente** o algoritmo `Ed25519`, ignorando o que o cabeçalho do token declarar;
- validade de 60 minutos, configurável, sem refresh token;
- o token leva o identificador do usuário, o nome de usuário e o e-mail.

## Alternativas consideradas

- **HMAC (HS256):** todo serviço que valida teria o segredo e poderia emitir tokens falsos.
- **Validar só no gateway:** inviável com o nginx gratuito.
- **Sessão no servidor:** cada requisição consultaria a autenticação ou o Redis, criando acoplamento.

## Consequências

- Um serviço comprometido não consegue se passar por outro usuário.
- Protege contra o ataque de troca de algoritmo e contra `alg: none`.
- O token não pode ser revogado antes de expirar: "sair" só descarta o token no navegador.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
