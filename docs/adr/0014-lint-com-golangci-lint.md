<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0014 — Lint com golangci-lint

- **Status:** aceita em 14/12/2026
- **Atende:** RT04, RC03

## Contexto

As regras do time proíbem erros ignorados, código morto e APIs depreciadas. `gofmt` e `go vet` não pegam essas três coisas.

## Decisão

**golangci-lint** no CI, com versão fixada (v2.16.0, com suporte ao Go 1.27) e só cinco linters: `errcheck`, `unused`, `staticcheck`, `govet` e `ineffassign`.

## Alternativas consideradas

- **Só `gofmt` e `go vet`:** não pegam erro ignorado, código morto nem API depreciada.
- **staticcheck sozinho:** pega código morto e API depreciada, mas não erro ignorado.
- **Muitos linters ligados:** gera ruído e discussões sobre estilo.

## Consequências

- As regras do `CONTRIBUTING.md` passam a ser verificadas por ferramenta, e não só na revisão.
- É uma ferramenta de CI: não entra no código nem no `go.mod`.
- Os nomes descritivos em português continuam sendo verificados na revisão dos PRs.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
