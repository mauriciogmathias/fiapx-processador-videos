<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# RFC-002 — Mensageria sem perda de pedidos

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 14/12/2026; última revisão em 30/12/2026, com a comparação atualizada com o Kafka |
| **Atende** | RF04, RF05, RC04, RL05, RL09 |
| **Relacionados** | [ADR-004 — Máquina de estados e idempotência](../adr/ADR-004-maquina-de-estados-e-idempotencia.md), [Contratos](../contratos.md) |
| **Reúne** | ADRs 0003 e 0018 da numeração antiga |

## 1. Contexto e problema

O enunciado exige que, em picos, nenhuma requisição se perca (RF05). No protótipo, o vídeo é processado dentro da requisição HTTP: se o servidor reinicia, o pedido se perde.

Entre "vídeo aceito" e "zip pronto" há vários pontos em que um pedido pode sumir: gravar e publicar, consumir e confirmar, falhar e tentar de novo. A decisão precisa cobrir todos.

## 2. Decisão

### 2.1 RabbitMQ 4.4, com filas quorum e AMQP 1.0

As filas quorum gravam as mensagens em disco e já trazem o que este sistema precisa: limite de entregas, espera antes de cada nova tentativa e mensagens mortas. O cliente é o oficial, `rabbitmq-amqp-go-client`, que reconecta sozinho e só considera publicada a mensagem que o RabbitMQ aceitou. Ele fica isolado no módulo `compartilhado`.

### 2.2 Outbox no envio

O registro do vídeo e o evento `video.enviado` são gravados na mesma transação. Um publicador em segundo plano envia os pendentes e só os marca depois da confirmação. Sem isso, uma queda entre gravar e publicar deixaria o vídeo preso em `RECEBIDO`.

### 2.3 Confirmação só no fim

O processador confirma a mensagem de entrada depois de gravar o zip **e** de o RabbitMQ aceitar o resultado. Se cair antes, a mensagem vai para outra réplica.

### 2.4 Como cada falha é tratada

| Situação | Resposta à fila | Por quê |
|---|---|---|
| Falha temporária | Devolve marcando a falha | Conta para o limite e aciona a espera: 30, 60 e 90 segundos |
| Falha permanente | Publica `video.falhou` e confirma | Com o descarte, a mensagem morta podia chegar antes do `video.falhou` e trocar o motivo real pelo genérico. Aconteceu em 12 de 12 vídeos num teste |
| Mensagem inválida, ou vídeo original ausente | Descarta | Vai direto para as mensagens mortas. Sem o original, o vídeo vira `ERRO` |
| Devolução simples, sem marcar falha | **Nunca** | Não conta para o limite e repetiria para sempre |

Esgotadas as 4 entregas, a mensagem morta leva o vídeo a `ERRO`, e uma cópia fica guardada para inspeção.

### 2.5 Tempos coerentes entre si

O limite do ffmpeg (5 min) é menor que o do tratamento inteiro (9 min), que é menor que o tempo de consumo da fila (10 min). O estouro do tempo de consumo não conta para o limite de entregas, então ele nunca pode ser a proteção.

O limite do ffmpeg veio de medição: um vídeo pesado, mas permitido (10 min em 1080p, 433 MB, com 1 CPU), leva 92 s no Mac arm64 e até 157 s no Linux x64 do CI. Dois ajustes chegaram a esses números: compressão mínima do PNG, sem perda de qualidade, e uma quantidade de threads que respeita a CPU do container.

### 2.6 Regras das filas em *policies*

Limite, espera, mensagens mortas e tempo de consumo ficam numa *policy* por fila. Como argumentos, eles seriam fixados na criação, e mudar um limite exigiria apagar a fila com as mensagens dela.

### 2.7 Envio com código único

A página dá um código a cada envio e o repete se a conexão cair. O banco não aceita dois vídeos do mesmo usuário com o mesmo código, então a repetição devolve o vídeo que já existe. O serviço de vídeos recebe 4 envios por vez e responde `503` com `Retry-After` aos demais, que a página repete sozinha.

As filas, os valores e o formato das mensagens estão nos [contratos](../contratos.md#4-filas).

## 3. Alternativas consideradas

- **Apache Kafka:** também citado no enunciado, mas mais pesado de operar. Nele, o limite de entregas só existe nos *share groups*, estáveis desde a versão [4.2](https://kafka.apache.org/blog/2026/02/17/apache-kafka-4.2.0-release-announcement/), de fevereiro de 2026. O RabbitMQ já reúne na própria fila o limite, a espera crescente e as mensagens mortas.
- **Publicar direto, sem outbox:** um erro entre gravar no banco e publicar perderia o pedido.
- **Filas de nova tentativa com TTL:** padrão antigo e muito usado, mas exige 6 filas a mais e código de republicação.
- **Esperar dentro do processador:** ocuparia uma réplica parada e perderia a espera se ela caísse.
- **Cliente `amqp091-go`:** mantido e sem dependências, mas sem reconexão automática. Ela teria de ser escrita à mão, justamente no requisito central.

## 4. Consequências

### Positivas

- Um pedido aceito sobrevive à queda de qualquer serviço e do próprio RabbitMQ. Conferido em 27/12/2026 com o [teste de carga](../../README.md#teste-de-carga): 200 vídeos, 50 enviados ao mesmo tempo, com o serviço de vídeos, o RabbitMQ e o processador derrubados por 10 s cada. Todos terminaram em `CONCLUIDO`, com um único e-mail cada.
- Um vídeo que derruba o processador termina em `ERRO`, em vez de ficar preso em `PROCESSANDO`.
- Um limite muda com a fila em uso, sem perder mensagens.

### Negativas / riscos

- A entrega é "pelo menos uma vez": mensagens podem chegar repetidas, e todo consumidor precisa ser idempotente ([ADR-004](../adr/ADR-004-maquina-de-estados-e-idempotencia.md)).
- A espera embutida é recente (RabbitMQ 4.3). Por isso foi validada antes, em 14/12/2026, com a topologia do projeto. O teste mostrou que a mensagem morta herda a contagem de entregas, e o limite daquela fila subiu para 7.
- Um vídeo que trave o ffmpeg só chega a `ERRO` em cerca de 23 min, depois das 4 tentativas.
- Não há limite de resolução: um vídeo 4K longo, com 1 CPU, pode passar dos 5 min numa máquina como a do CI. O [`medir_ffmpeg.sh`](../../infra/testes/medir_ffmpeg.sh) repete a medição.
- Numa rede lenta, um arquivo grande sobe inteiro antes de receber o `503`. `MAXIMO_ENVIOS_SIMULTANEOS` aumenta o limite.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
