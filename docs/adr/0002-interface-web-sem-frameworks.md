# ADR 0002 — Interface web em HTML, CSS e JavaScript puros

- **Status:** aceita em 14/12/2026
- **Atende:** RF01, RF03, RF07

## Contexto

O PDF descreve um sistema de back-end; a única exigência de interface é enviar o vídeo, ver o status e baixar o zip. O projeto base, mostrado aos investidores, é uma página web. Havia a ideia inicial de usar Flutter.

## Decisão

Uma página web simples, em HTML, CSS e JavaScript puros (módulos ES), servida pelo nginx, com um design system próprio em CSS. Texto vindo do servidor ou do usuário é sempre inserido com `textContent`, nunca com `innerHTML`.

## Alternativas consideradas

- **Flutter:** só substituiria a página, traria uma segunda linguagem e não contribuiria para nenhum requisito do PDF.
- **Framework JavaScript (React, Vue):** dependências e etapa de build sem necessidade para três telas.

## Consequências

- Nenhuma etapa de build nem dependência no front-end.
- Corrige a injeção de texto com `innerHTML` do projeto base (`main.go:437` e `main.go:448`).
- Componentes reutilizáveis precisam ser organizados à mão, pelo design system.
