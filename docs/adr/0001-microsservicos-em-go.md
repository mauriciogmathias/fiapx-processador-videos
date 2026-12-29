<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0001 — Microsserviços em Go, priorizando a biblioteca padrão

- **Status:** aceita em 14/12/2026
- **Atende:** RC02, RT02, RT04

## Contexto

O PDF pede microsserviços, escala e qualidade, mas não define a linguagem. O projeto base é um monolito em Go com o framework Gin, sem testes e com o processamento acoplado ao servidor HTTP.

## Decisão

Quatro serviços em Go (autenticação, vídeos, processador e notificação), num monorepo com `go.work` e um módulo por serviço, tudo na pasta `backend/`; a página web fica em `frontend/`. Cada serviço segue Clean Architecture (`dominio`, `casosdeuso`, `adaptadores`, `infraestrutura`). A biblioteca padrão vem primeiro: `net/http` no lugar do Gin, `log/slog`, `archive/zip`, `os/exec`, `crypto/*`, `uuid` e `testing`. Dependências externas só em último caso, aprovadas pelo grupo e isoladas atrás de interfaces.

## Alternativas consideradas

- **Manter o monolito e só organizar o código:** não atende ao pedido de microsserviços nem permite escalar o processamento separadamente.
- **Outra linguagem:** perderia a continuidade com o projeto base e exigiria reescrever tudo.

## Consequências

- O processador escala sozinho, sem levar junto a API.
- Menos dependências para atualizar e auditar, com o custo de escrever à mão partes simples (JWT, cliente Redis, métricas).
- Cada serviço é testado de forma isolada; o domínio não depende de banco, fila nem HTTP.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
