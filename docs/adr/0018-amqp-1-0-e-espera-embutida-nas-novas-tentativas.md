<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0018 — Cliente AMQP 1.0 e espera embutida nas novas tentativas

- **Status:** aceita em 14/12/2026; revisada em 21/12/2026 (falha permanente), em 22/12/2026 (regras em *policies*) e em 23/12/2026 (tempo e CPU do ffmpeg)
- **Atende:** RF05, RL09, RC04
- **Substitui em parte:** [ADR 0003](0003-mensageria-sem-perda-de-pedidos.md), nas novas tentativas e na forma de devolver mensagens à fila

## Contexto

A revisão do manual do RabbitMQ, em 14/12/2026, mostrou três problemas e uma simplificação no desenho do ADR 0003:

1. Desde o RabbitMQ 4.3, devolver a mensagem com `basic.nack` **não conta** para o limite de entregas. O próprio manual avisa que, assim, uma mensagem problemática pode ser reentregue indefinidamente.
2. O estouro do tempo de consumo (*consumer timeout*) também **não conta** para o limite. Um vídeo que trave o ffmpeg seria reentregue para sempre.
3. Para aplicações novas, a equipe do RabbitMQ recomenda o protocolo **AMQP 1.0** e o cliente oficial `rabbitmq-amqp-go-client`, no lugar do `amqp091-go`, que não reconecta sozinho.
4. Desde o RabbitMQ 4.3, as filas quorum têm **espera embutida antes da reentrega** (*delayed retry*), o que dispensa as filas de nova tentativa com TTL.

## Decisão

- **Cliente `rabbitmq-amqp-go-client`** (AMQP 1.0, oficial), isolado na camada de infraestrutura. Ele reconecta sozinho, cria entidades duráveis e mensagens persistentes por padrão, e só considera publicada a mensagem que o broker aceitou.
- **RabbitMQ fixado na série 4.4** (a espera embutida exige 4.3 ou superior).
- **Espera embutida** nas filas de trabalho: `delayed-retry-type: all`, mínimo de 30 s e máximo de 5 min. A espera cresce de forma linear com o número de falhas (30 s, 60 s, 90 s). Com o limite de 3, a mensagem tem até 4 entregas (a primeira e 3 novas tentativas); a quarta falha a manda para as mensagens mortas, e o caminho já aprovado leva o vídeo a `ERRO`. A fila `videos.mensagens-mortas` usa limite 7, porque a mensagem morta chega com a contagem herdada da fila de origem.
- **Regras das filas em *policies*** (revisto em 22/12/2026): limite de entregas, espera, mensagens mortas e tempo de consumo ficam numa policy por fila, e só o tipo `quorum` é argumento. Como argumentos, eles eram fixados na criação, e mudar um limite exigia apagar a fila com as mensagens dela.
- **Como cada consumidor responde a uma mensagem:**
  - sucesso: `Accept`;
  - falha temporária: `RequeueWithAnnotationsAndDeliveryFailed` com falha marcada, que conta para o limite e aciona a espera;
  - mensagem inválida: `Discard`, que manda direto para as mensagens mortas;
  - falha permanente: `Accept`, depois que o broker aceita o `video.falhou` (revisto em 21/12/2026: com `Discard`, a mensagem morta podia chegar antes do `video.falhou` e trocar o motivo real pelo genérico; aconteceu em 12 de 12 vídeos com o serviço de vídeos parado por alguns segundos);
  - **nunca** `Requeue` simples, que não conta para o limite.
- **Tempo máximo do ffmpeg menor que o tempo de consumo da fila:** o processador interrompe o ffmpeg ao passar do limite e devolve a mensagem marcando falha, que conta. Assim o estouro do tempo de consumo do broker nunca é o mecanismo de proteção. Valores: ffmpeg em 5 min (eram 3 min até 23/12/2026) e tempo de consumo em 10 min. Um vídeo que trave o ffmpeg chega a `ERRO` em cerca de 23 min (4 tentativas e as esperas), e não em cerca de 43 min, como seria com o limite de 10 min.
- **ffmpeg ajustado à CPU do container** (revisto em 23/12/2026): a primeira medição, de 40 s, usou um vídeo leve demais. Um vídeo pesado, mas permitido (10 min em 1080p, 433 MB, com 1 CPU), passava do limite de então, 3 min, e terminaria em `ERRO`. Dois ajustes o levaram a 92 s no Mac arm64 e a 157 s no Linux x64 do CI: o nível 1 de compressão do PNG, que não perde qualidade e deixa o arquivo até uns 20% maior num vídeo pesado, e uma quantidade de threads que respeita o limite de CPU do container (no mínimo 2). Como os 157 s deixavam só 23 s de folga, o limite subiu para 5 min. **Limite conhecido:** não há limite de resolução, e um vídeo 4K longo, com 1 CPU, ainda pode passar dos 5 min numa máquina como a do CI (de 170 a 230 s no Mac, extrapolados de amostras de 20 s, o que daria de 290 a 390 s no CI) e usa cerca de 280 MB de memória. No compose não há limite de CPU; no Kubernetes, cada réplica tem até 2 CPUs e 1 GiB de memória, escolhidos com esses números. O `infra/testes/medir_ffmpeg.sh` repete a medição, e o CI o roda em Linux x64 quando a versão ou os argumentos do ffmpeg mudam.
- Na publicação, o resultado `released` (a mensagem não chegou a nenhuma fila) é tratado como falha.

## Alternativas consideradas

- **Filas de nova tentativa com TTL** (desenho original do ADR 0003): padrão antigo e muito usado, mas exige 6 filas extras e código de republicação no processador e na notificação. Continua documentado como alternativa, caso a espera embutida não se comporte como o manual descreve.
- **`amqp091-go`:** sem dependências, mantido, mas sem reconexão automática. A reconexão teria de ser escrita à mão, justamente no requisito central (RF05).
- **Regras como argumentos das filas** (como estava até 22/12/2026): tudo num lugar só, mas o RabbitMQ não altera os argumentos de uma fila que já existe e ignora, sem avisar, a importação com valores novos.

## Consequências

- Menos filas e menos código: uma queda do processador e uma falha temporária seguem o mesmo caminho.
- A espera é linear e não exponencial, o que basta para uma indisponibilidade breve do armazenamento ou do servidor de e-mail.
- O cliente traz dependências indiretas (cliente AMQP 1.0 da Azure, OpenTelemetry, entre outras), todas isoladas na infraestrutura.
- A espera embutida é um recurso recente (4.3). Por isso foi validada em 14/12/2026 com o RabbitMQ 4.4.1 e o cliente v1.6.1, criando exatamente a topologia do contrato:
  - o broker aceitou todos os argumentos das filas;
  - falha marcada e queda do consumidor contam para o limite e são reentregues após 30 s, 60 s e 90 s; na quarta falha, a mensagem chega a `videos.mensagens-mortas` e à inspeção;
  - `Requeue` simples e estouro do tempo de consumo também esperam 30 s, mas **não contam**, confirmando as regras acima;
  - publicar sem fila de destino retorna `released`;
  - o teste revelou que a mensagem morta herda a contagem de entregas: com limite 3, `videos.mensagens-mortas` não faria nenhuma nova tentativa. Com limite 7, fez as 3 previstas antes da inspeção.
- As policies foram validadas em 22/12/2026 com o mesmo broker: esperas de 30 s, 60 s e 90 s, mensagens mortas depois da quarta entrega e limite trocado com uma mensagem na fila, sem perdê-la.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
