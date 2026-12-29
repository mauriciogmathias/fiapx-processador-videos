<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0002 — Interface web em HTML, CSS e JavaScript puros

- **Status:** aceita em 14/12/2026; revisada em 23/12/2026, com o visual da FIAP e da POSTECH, a fonte Montserrat e as regras separadas da tela e testadas
- **Atende:** RF01, RF03, RF07

## Contexto

O PDF descreve um sistema de back-end; a única exigência de interface é enviar o vídeo, ver o status e baixar o zip. O projeto base, mostrado aos investidores, é uma página web. Havia a ideia inicial de usar Flutter.

## Decisão

Uma página web simples, em HTML, CSS e JavaScript puros (módulos ES), servida pelo nginx, com um design system próprio em CSS. O visual segue os sites da FIAP e da POSTECH: fundo preto, magenta, linhas finas e títulos em letra fina e maiúscula. Texto vindo do servidor ou do usuário é sempre inserido com `textContent`, nunca com `innerHTML`.

## Alternativas consideradas

- **Flutter:** só substituiria a página, traria uma segunda linguagem e não contribuiria para nenhum requisito do PDF.
- **Framework JavaScript (React, Vue):** dependências e etapa de build sem necessidade para uma página deste tamanho.

## Consequências

- Nenhuma etapa de build nem dependência no front-end.
- Corrige a injeção de texto com `innerHTML` do projeto base (`main.go:437` e `main.go:448`).
- A fonte dos sites da FIAP (Gotham) é paga. No lugar dela vai a Montserrat, de licença livre (SIL OFL 1.1), guardada em `frontend/pagina/fontes/` para a página não depender de outro servidor. Os desenhos da página são próprios.
- As regras da página ficam separadas do desenho da tela (`frontend/pagina/scripts/regras/` e `tela/`), e são testadas com o executor de testes do Node, sem instalar pacotes. O Node só roda os testes; a página não depende dele.
- Componentes reutilizáveis precisam ser organizados à mão, pelo design system.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
