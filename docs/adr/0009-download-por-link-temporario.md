# ADR 0009 — Download por link temporário

- **Status:** aceita em 14/12/2026
- **Atende:** RF03, RL03 (DP02)

## Contexto

O zip só pode ser baixado pelo dono. Um link comum (`<a href>`) não envia o cabeçalho `Authorization`, e o zip pode ter vários GB, então não pode ser carregado inteiro na memória do navegador.

## Decisão

A página pede um link ao serviço de vídeos, enviando o token. O serviço confere se o vídeo é do usuário e está `CONCLUIDO`, e devolve uma URL com um **token de download** assinado com HMAC (biblioteca padrão), válido por poucos minutos e só para aquele vídeo. O navegador abre a URL, e o serviço transmite o zip do MinIO em streaming.

## Alternativas consideradas

- **`fetch` e blob:** carrega o zip inteiro na memória do navegador.
- **Token em cookie HttpOnly:** mudaria a autenticação de toda a API e exigiria proteção contra CSRF.
- **URL pré-assinada do MinIO:** exporia o MinIO ao navegador, e a assinatura depende do host, o que costuma quebrar atrás de proxy.

## Consequências

- O resto da API continua com o token no cabeçalho.
- O MinIO nunca fica exposto ao navegador.
- O link pode aparecer no histórico ou em logs, mas expira em minutos e só vale para aquele arquivo.
