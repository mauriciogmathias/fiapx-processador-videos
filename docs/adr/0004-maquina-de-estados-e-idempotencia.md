<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0004 — Máquina de estados só para a frente e idempotência por serviço

- **Status:** aceita em 14/12/2026; revisada em 28/12/2026, com o nome do armazenamento atual
- **Atende:** RF05, RF07, RL06, RL16

## Contexto

Com entrega "pelo menos uma vez" ([ADR 0003](0003-mensageria-sem-perda-de-pedidos.md)), os eventos podem chegar repetidos e fora de ordem. Um `video.processando` atrasado não pode fazer um vídeo `CONCLUIDO` voltar atrás, e um evento repetido não pode gerar dois e-mails.

## Decisão

- O domínio do serviço de vídeos tem uma **máquina de estados** `RECEBIDO → PROCESSANDO → CONCLUIDO | ERRO` que só anda para a frente. `CONCLUIDO` e `ERRO` são finais. Ela aceita pular o `PROCESSANDO` quando esse evento chega depois do resultado. Os eventos levam o número da tentativa, e um evento atrasado é descartado.
- **Idempotência por serviço:**
  - o serviço de vídeos ignora transições repetidas;
  - o processador, se o zip daquele vídeo já existe no armazenamento, só republica o resultado;
  - o serviço de notificação registra as notificações enviadas e não envia de novo.
- O identificador de cada vídeo é um **UUID v7**, no lugar do timestamp do projeto base.

## Alternativas consideradas

- **Só idempotência, sem máquina de estados:** resolve repetição, mas não resolve ordem.
- **Exigir entrega "exatamente uma vez":** não é garantido pelo RabbitMQ e custaria muito mais complexidade.

## Consequências

- O status mostrado ao usuário nunca regride.
- Corrige a colisão do projeto base, em que dois envios no mesmo segundo misturavam os frames.
- Ainda existe uma janela pequena em que um e-mail pode sair duas vezes (queda entre enviar e registrar), aceitável para uma notificação.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
