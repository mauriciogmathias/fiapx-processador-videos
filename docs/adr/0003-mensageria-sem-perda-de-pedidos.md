<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0003 — RabbitMQ com filas quorum, outbox e confirmação de publicação

- **Status:** aceita em 14/12/2026; revisada em 28/12/2026, com o código único do envio; novas tentativas e devolução de mensagens substituídas pelo [ADR 0018](0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md)
- **Atende:** RF04, RF05, RC04, RL09

## Contexto

O PDF exige que, em picos, nenhuma requisição se perca (RF05). No projeto base, o vídeo é processado dentro da requisição HTTP: se o servidor reinicia, o pedido se perde. Entre "vídeo aceito" e "zip pronto" há vários pontos em que um pedido pode sumir: gravar e publicar, consumir e confirmar, falhar e tentar de novo.

## Decisão

- **RabbitMQ com filas quorum**, mensagens persistentes, *ack* manual só ao fim do processamento e *prefetch* controlado.
- **Padrão outbox** no serviço de vídeos: o evento é gravado na mesma transação do registro do vídeo e publicado depois, com confirmação de publicação do broker.
- O **processador** publica o resultado com confirmação e só depois confirma a mensagem de entrada.
- **Envio com código único:** a página dá um código a cada envio e o repete com o mesmo código se a conexão cair. O banco não aceita dois vídeos do usuário com o mesmo código, então a repetição devolve o vídeo que já existe.
- **Novas tentativas com espera crescente** por filas com TTL, que devolvem a mensagem à fila principal. Falhas permanentes não são repetidas.
- **Limite de entregas** da fila quorum e **exchange de mensagens mortas**, que entrega uma cópia ao serviço de vídeos (que marca o vídeo como `ERRO`) e guarda outra numa fila para inspeção.
- `consumer_timeout` coerente com a duração máxima do vídeo.

## Alternativas consideradas

- **Apache Kafka:** também citado no PDF, mas mais pesado de operar, e sem filas de nova tentativa nem limite de entregas prontos.
- **Publicar direto, sem outbox:** um erro entre gravar no banco e publicar deixaria o vídeo preso em `RECEBIDO`.
- **Esperar dentro do processador para tentar de novo:** ocuparia uma réplica parada e perderia a espera se ela caísse.

## Consequências

- Um pedido aceito sobrevive à queda de qualquer serviço e do próprio broker. Conferido em 27/12/2026 com o `infra/testes/verificar_carga.sh`: num pico de 200 vídeos, 50 enviados ao mesmo tempo, com o serviço de vídeos, o RabbitMQ e o processador derrubados por 10 s cada, todos terminaram em `CONCLUIDO`, com um único e-mail cada.
- O serviço de vídeos recebe 4 envios por vez. Os demais recebem `503` com `Retry-After`, e a página os repete sozinha: o pico espera em vez de derrubar o serviço. Numa rede lenta, um arquivo grande sobe inteiro antes de receber essa resposta e gasta rede à toa; `MAXIMO_ENVIOS_SIMULTANEOS` aumenta o limite.
- A página retoma sozinha um envio que caiu, do zero e até 3 vezes. A lista traz o código de cada vídeo: se ele já tinha chegado, a página nem repete o envio.
- A entrega é "pelo menos uma vez": mensagens podem chegar repetidas, por isso todo consumidor é idempotente ([ADR 0004](0004-maquina-de-estados-e-idempotencia.md)).
- Um vídeo que derruba o processador vai para as mensagens mortas e termina em `ERRO`, em vez de ficar preso em `PROCESSANDO`.
- A topologia de filas (principal, novas tentativas e mensagens mortas) faz parte dos scripts de criação de recursos.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
