# ADR 0011 — Atualização da lista por polling

- **Status:** aceita em 14/12/2026
- **Atende:** RF07, RL06 (DP04)

## Contexto

A lista de vídeos precisa mostrar o status atualizado sem o usuário recarregar a página.

## Decisão

A página consulta a lista a cada 5 segundos (configurável), **só enquanto houver vídeo em `RECEBIDO` ou `PROCESSANDO`**. Ela para quando todos estão em status final e pausa quando a aba não está visível. O cache no Redis absorve as consultas repetidas.

## Alternativas consideradas

- **Server-Sent Events:** tempo real, mas cada evento da fila chega a uma única réplica, e o usuário pode estar conectado em outra. Exigiria distribuir os eventos entre réplicas, e conexões longas complicam o desligamento gracioso e a escala.
- **WebSocket:** os mesmos problemas, com mais complexidade.

## Consequências

- Nenhum código extra no servidor, e funciona com qualquer número de réplicas.
- O status aparece com até 5 segundos de atraso, aceitável para um processamento que leva minutos.
- Sem vídeo em andamento, a página não faz consulta nenhuma.
