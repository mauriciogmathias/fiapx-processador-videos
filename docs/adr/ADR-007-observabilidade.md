<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# ADR-007 — Observabilidade com Prometheus, Grafana e Jaeger

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 23/12/2026 |
| **Atende** | RL12, RL21; ajuda a acompanhar RF04, RF05 e RF08 |
| **Relacionados** | [RFC-002 — Mensageria](../rfc/RFC-002-mensageria-sem-perda-de-pedidos.md) |
| **Reúne** | ADRs 0021 e 0022 da numeração antiga |

## Contexto

O enunciado sugere o monitoramento com Prometheus e Grafana. Sem ele, só os logs mostram se a fila cresce ou se os vídeos falham. E, como cada vídeo passa por três serviços e quatro mensagens, as métricas dizem que algo está lento, mas não em qual vídeo nem em qual etapa.

## Decisão

**Métricas**

- Cada serviço entrega `GET /metricas` na rede interna. O Prometheus coleta a cada 10 segundos, e o Grafana mostra um painel único, que muda só pelo repositório.
- O formato de texto do Prometheus é escrito à mão, sem dependência nova.
- Vídeos por status e eventos pendentes vêm do banco a cada coleta, porque contadores em memória voltariam a zero a cada reinício.
- O tamanho das filas vem do próprio RabbitMQ.
- Uma réplica que some deixa de contar em até 30 segundos. O padrão, de 5 minutos, mostraria réplicas inexistentes.

**Rastreamento**

- Cada vídeo tem **um rastro**, do envio ao e-mail, com o tempo de cada etapa. Usa a biblioteca oficial do OpenTelemetry, e o Jaeger mostra a linha do tempo.
- O rastro atravessa a fila na propriedade `traceparent` da mensagem e fica gravado na outbox, que publica depois.
- O `idRastro` aparece nos logs e liga cada linha à sua linha do tempo.
- As consultas não abrem rastro: a página repete a listagem a cada 5 segundos, e isso tiraria os vídeos da memória do Jaeger.
- Métricas e rastros levam só identificadores e resultados, nunca nome, e-mail, nome de arquivo nem token.

As métricas estão descritas no [README](../../README.md#métricas).

## Alternativas consideradas

1. **Biblioteca oficial do Prometheus:** traria módulos novos para todos os serviços, com muito mais do que o projeto usa.
2. **ELK:** centraliza logs, não métricas, e pede bem mais memória que o resto do sistema junto.
3. **Protocolo de rastreamento escrito à mão:** o envio em lote e o descarte sob carga são complexos demais.
4. **Grafana Tempo:** pede armazenamento próprio. Trocar o Jaeger por ele muda só o endereço de envio.

## Consequências

### Positivas

- Uma falha no monitoramento não afeta os vídeos: com o Jaeger fora do ar, só o rastro se perde.
- Uma nova tentativa aparece no mesmo rastro, ao lado da anterior.

### Negativas

- Não há alertas automáticos: o painel precisa ser olhado.
- O Jaeger guarda só os 5.000 rastros mais novos, em memória. Em produção, precisaria de um banco próprio.
- O Prometheus e o Jaeger não pedem senha. As portas deles só atendem a própria máquina, e os dados não têm nada pessoal.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
