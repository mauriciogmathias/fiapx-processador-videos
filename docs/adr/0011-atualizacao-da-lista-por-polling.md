# ADR 0011 — Atualização da lista por polling

- **Status:** aceita em 14/12/2026; revisada em 28/12/2026, com a consulta durante um envio pendente
- **Atende:** RF07, RL06 (DP04)

## Contexto

A lista de vídeos precisa mostrar o status atualizado sem o usuário recarregar a página.

## Decisão

A página consulta a lista a cada 5 segundos (configurável), **só enquanto houver vídeo em `RECEBIDO` ou `PROCESSANDO`**. Ela para quando todos estão em status final e pausa quando a aba não está visível. A exceção é um envio que ainda não terminou: a página continua consultando, mesmo com a aba escondida, porque é a lista que percebe a volta da conexão e retoma o envio ([ADR 0003](0003-mensageria-sem-perda-de-pedidos.md)). O cache no Redis absorve as consultas repetidas.

## Alternativas consideradas

- **Server-Sent Events:** tempo real, mas cada evento da fila chega a uma única réplica, e o usuário pode estar conectado em outra. Exigiria distribuir os eventos entre réplicas, e conexões longas complicam o desligamento gracioso e a escala.
- **WebSocket:** os mesmos problemas, com mais complexidade.

## Consequências

- Nenhum código extra no servidor, e funciona com qualquer número de réplicas.
- O status aparece com até 5 segundos de atraso, aceitável para um processamento que leva minutos.
- Sem vídeo em andamento nem envio pendente, a página não faz consulta nenhuma.
