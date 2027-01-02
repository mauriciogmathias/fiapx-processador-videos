<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# ADR-001 — Microsserviços em Go, com a biblioteca padrão primeiro

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 14/12/2026 |
| **Atende** | RC02, RC03, RT02, RT04 |
| **Relacionados** | [ADR-003 — Padrão de comunicação](ADR-003-padrao-de-comunicacao.md) |
| **Reúne** | ADRs 0001 e 0014 da numeração antiga |

## Contexto

O enunciado pede microsserviços, escala e qualidade, mas não define a linguagem. O protótipo é um monolito em Go com o framework Gin, sem testes e com o processamento preso ao servidor HTTP.

## Decisão

- **Quatro serviços em Go:** autenticação, vídeos, processador e notificação, cada um com o próprio módulo, imagem e testes, no mesmo repositório.
- **Clean Architecture em cada um:** `dominio`, `casosdeuso`, `adaptadores` e `infraestrutura`, com as dependências apontando para dentro.
- **Biblioteca padrão primeiro:** `net/http` no lugar do Gin, `log/slog`, `archive/zip`, `os/exec`, `crypto/*` e `testing`. Uma dependência externa só entra quando fazer à mão for complexo ou arriscado, como nos protocolos do PostgreSQL e do RabbitMQ, e fica atrás de uma interface.
- **golangci-lint no CI**, com versão fixada e cinco linters: `errcheck`, `unused`, `staticcheck`, `govet` e `ineffassign`. O `gofmt` e o `go vet` sozinhos não pegam erro ignorado, código morto nem API obsoleta.

O papel de cada serviço está no [README](../../README.md#microsserviços).

## Alternativas consideradas

1. **Manter o monolito e só organizar o código:** não atende ao pedido de microsserviços nem permite escalar o processamento separadamente.
2. **Outra linguagem:** perderia a continuidade com o protótipo e exigiria reescrever tudo.
3. **Muitos linters ligados:** gera ruído e discussões sobre estilo.

## Consequências

### Positivas

- O processador escala sozinho, sem levar junto a API.
- Há menos dependências para atualizar e auditar.
- O domínio é testado sem banco, fila nem HTTP.

### Negativas

- Partes simples são escritas à mão, como o JWT, o cliente do Redis e o formato das métricas, e precisam dos próprios testes.
- Os nomes descritivos em português não são conferidos por ferramenta, só na revisão dos PRs.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
