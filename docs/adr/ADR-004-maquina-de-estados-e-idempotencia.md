<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# ADR-004 — Máquina de estados e idempotência

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 14/12/2026; última revisão em 28/12/2026 |
| **Atende** | RF05, RF07, RL06, RL16 |
| **Relacionados** | [RFC-002 — Mensageria](../rfc/RFC-002-mensageria-sem-perda-de-pedidos.md) |
| **Reúne** | ADR 0004 da numeração antiga |

## Contexto

Com a entrega "pelo menos uma vez", os eventos podem chegar repetidos e fora de ordem. Um `video.processando` atrasado não pode fazer um vídeo `CONCLUIDO` voltar atrás, e um evento repetido não pode gerar dois e-mails.

## Decisão

- O domínio do serviço de vídeos tem uma **máquina de estados** que só anda para a frente: `RECEBIDO → PROCESSANDO → CONCLUIDO | ERRO`. Os dois últimos são finais. Ela aceita pular o `PROCESSANDO`, quando esse evento chega depois do resultado, para o vídeo nunca ficar preso.
- **Cada serviço é idempotente do seu jeito:**
  - o de vídeos ignora transições repetidas;
  - o processador, se o zip daquele vídeo já existe, só publica o resultado de novo;
  - o de notificação registra cada aviso enviado e não o repete.
- O identificador de cada vídeo é um **UUID v7**, no lugar do horário usado pelo protótipo.

A tabela com cada transição está no [README](../../README.md#ciclo-do-vídeo).

## Alternativas consideradas

1. **Só idempotência, sem máquina de estados:** resolve a repetição, mas não a ordem.
2. **Exigir entrega "exatamente uma vez":** o RabbitMQ não garante, e custaria muito mais complexidade.

## Consequências

### Positivas

- O status mostrado ao usuário nunca volta atrás.
- Acaba a colisão do protótipo, em que dois envios no mesmo segundo misturavam as imagens.

### Negativas

- Resta uma janela pequena em que um e-mail pode sair duas vezes: uma queda entre enviar e registrar. É aceitável para um aviso.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
