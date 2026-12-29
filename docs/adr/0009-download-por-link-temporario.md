<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0009 — Download por link temporário

- **Status:** aceita em 14/12/2026; revisada em 28/12/2026, com o nome do armazenamento atual
- **Atende:** RF03, RL03

## Contexto

O zip só pode ser baixado pelo dono. Um link comum (`<a href>`) não envia o cabeçalho `Authorization`, e o zip pode ter vários GB, então não pode ser carregado inteiro na memória do navegador.

## Decisão

A página pede um link ao serviço de vídeos, enviando o token. O serviço confere se o vídeo é do usuário e está `CONCLUIDO`, e devolve uma URL com um **token de download** assinado com HMAC (biblioteca padrão), válido por poucos minutos e só para aquele vídeo. O navegador abre a URL, e o serviço transmite o zip do armazenamento em streaming.

## Alternativas consideradas

- **`fetch` e blob:** carrega o zip inteiro na memória do navegador.
- **Token em cookie HttpOnly:** mudaria a autenticação de toda a API e exigiria proteção contra CSRF.
- **URL pré-assinada do armazenamento:** exporia o armazenamento ao navegador, e a assinatura depende do host, o que costuma quebrar atrás de proxy.

## Consequências

- O resto da API continua com o token no cabeçalho.
- O armazenamento nunca fica exposto ao navegador.
- O link pode aparecer no histórico ou em logs, mas expira em minutos e só vale para aquele arquivo.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
