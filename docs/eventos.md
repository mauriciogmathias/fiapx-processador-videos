<kbd>[⬅ Voltar ao README](../README.md)</kbd>

[Requisitos](requisitos.md) · [Arquitetura](arquitetura.md) · [Fluxos](fluxos.md) · [API](api.md) · **Eventos** · [Banco de dados](banco-de-dados.md) · [Decisões](adr/README.md)

# Eventos e topologia do RabbitMQ

Como os serviços conversam pela fila: exchanges, filas e o formato de cada mensagem. Decisões em [ADR 0003](adr/0003-mensageria-sem-perda-de-pedidos.md), [ADR 0004](adr/0004-maquina-de-estados-e-idempotencia.md), [ADR 0010](adr/0010-notificacao-pedida-pelo-servico-de-videos.md) e [ADR 0018](adr/0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md).

Os serviços usam o protocolo **AMQP 1.0**, com o cliente oficial `rabbitmq-amqp-go-client`, num RabbitMQ da série **4.4**. A topologia abaixo está em [`infra/mensageria/definicoes.json`](../infra/mensageria/definicoes.json), importado pelo próprio container logo depois que o broker sobe (carregá-lo pela configuração impediria a criação do usuário da aplicação, que vem das variáveis de ambiente); os serviços não declaram filas.

- [Topologia](#topologia)
- [Publicação](#publicação)
- [Envelope](#envelope)
- [Mensagens](#mensagens)
  - [`video.enviado`](#videoenviado)
  - [`video.processando`](#videoprocessando)
  - [`video.processado`](#videoprocessado)
  - [`video.falhou`](#videofalhou)
  - [`notificacao.solicitada`](#notificacaosolicitada)
  - [`senha-nova.solicitada`](#senha-novasolicitada)
  - [Mensagem morta de `video.enviado`](#mensagem-morta-de-videoenviado)
- [Como cada consumidor responde a uma mensagem](#como-cada-consumidor-responde-a-uma-mensagem)

## Topologia

```mermaid
flowchart LR
    videos["Serviço de Vídeos"] -->|"video.enviado<br/>notificacao.solicitada"| eventos{{"fiapx.eventos<br/>topic"}}
    processador["Processador"] -->|"video.processando<br/>video.processado<br/>video.falhou"| eventos
    eventos -->|"video.enviado"| filaProcessador[["processador.videos-enviados"]]
    eventos -->|"video.processando<br/>video.processado<br/>video.falhou"| filaStatus[["videos.eventos-status"]]
    autenticacao["Serviço de Autenticação"] -->|"senha-nova.solicitada"| eventos
    eventos -->|"notificacao.solicitada<br/>senha-nova.solicitada"| filaNotificacao[["notificacao.pedidos"]]
    filaProcessador --> processador
    filaStatus --> videos
    filaNotificacao --> notificacao["Serviço de Notificação"]
    filaProcessador -.->|"descarte ou limite de entregas"| mortas{{"fiapx.mensagens-mortas<br/>topic"}}
    filaStatus -.-> mortas
    filaNotificacao -.-> mortas
    mortas -->|"video.enviado"| filaMortasVideos[["videos.mensagens-mortas"]]
    mortas -->|"#"| filaInspecao[["inspecao.mensagens-mortas"]]
    filaMortasVideos --> videos
```

| Elemento | Tipo | Configuração |
|---|---|---|
| `fiapx.eventos` | Exchange topic, durável | Recebe todos os eventos |
| `processador.videos-enviados` | Fila quorum | `video.enviado`; consumida pelo processador |
| `videos.eventos-status` | Fila quorum | `video.processando`, `video.processado`, `video.falhou`; consumida pelo serviço de vídeos |
| `notificacao.pedidos` | Fila quorum | `notificacao.solicitada` e `senha-nova.solicitada`; consumida pelo serviço de notificação |
| `fiapx.mensagens-mortas` | Exchange topic, durável | Recebe as mensagens descartadas ou que passaram do limite de entregas, mantendo a chave de roteamento original |
| `videos.mensagens-mortas` | Fila quorum | `video.enviado` morto; o serviço de vídeos marca o vídeo como `ERRO` |
| `inspecao.mensagens-mortas` | Fila quorum | `#` (todas); guardadas para inspeção, ninguém consome |

Na criação, cada fila recebe só o tipo `quorum` (replicada e durável), que não pode mudar depois. As outras regras ficam numa *policy* por fila, com o mesmo nome dela, no mesmo arquivo: assim um limite muda com a fila em uso, sem apagá-la nem perder mensagens ([ADR 0018](adr/0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md)).

Nunca defina essas regras também como argumento da fila (`x-...`): com os dois definidos, o argumento pode anular a policy (no `delivery-limit`, por exemplo, vale o menor valor).

Regras das três filas de trabalho:

| Regra | Valor | Por quê |
|---|---|---|
| `delivery-limit` | `3` no processador; `10` em `videos.eventos-status` e `notificacao.pedidos`, explicado abaixo | Com 3, até 4 entregas: a primeira e 3 novas tentativas. A quarta falha manda a mensagem para as mensagens mortas |
| `delayed-retry-type` | `all` | Toda devolução espera antes de ser reentregue |
| `delayed-retry-min` | `30000` (30 s) | Espera de 30 s × número de falhas: 30 s, 60 s, 90 s |
| `delayed-retry-max` | `300000` (5 min) | Teto da espera |
| `dead-letter-exchange` | `fiapx.mensagens-mortas` | Destino das mensagens mortas |
| `dead-letter-strategy` | `at-least-once` | A mensagem não se perde nem no caminho para as mensagens mortas |
| `overflow` | `reject-publish` | Exigido pela estratégia `at-least-once` |
| `consumer-timeout` | `600000` (10 min), só na fila do processador | Sempre maior que o tempo máximo do ffmpeg (5 min), cobrindo também o download do vídeo e o envio do zip |

A fila `videos.eventos-status` usa `delivery-limit: 10`. A única falha temporária do serviço de vídeos é o banco fora do ar, e com o limite 3 as novas tentativas acabariam em cerca de 3 min: o `video.processado` ou o `video.falhou` iria só para a inspeção, e o vídeo ficaria em `PROCESSANDO` para sempre, sem e-mail (RF05). Com 10, as esperas (30 s a 300 s) cobrem cerca de 27 min, mais que os cerca de 25 min de reconexão ao RabbitMQ.

A fila `notificacao.pedidos` usa o mesmo limite 10: com 3, um SMTP ou um banco fora do ar por mais de 3 min faria o pedido ir para a inspeção, e o dono do vídeo ficaria sem o e-mail (RF08).

A fila `videos.mensagens-mortas` tem as mesmas regras (sem o tempo de consumo), com duas diferenças:

- `delivery-limit: 7`: a mensagem morta chega **com a contagem de entregas herdada** da fila de origem (até 4). Com o limite 3, a primeira falha do serviço de vídeos já a mandaria para a inspeção, sem nova tentativa, e o vídeo nunca chegaria a `ERRO`. O limite 7 garante pelo menos 3 novas tentativas (150 s, 180 s e 210 s de espera, já que a espera usa a contagem herdada).
- `dead-letter-routing-key: inspecao`: se o serviço de vídeos falhar repetidamente ao tratar uma mensagem morta, ela vai só para `inspecao.mensagens-mortas`, sem voltar para a própria fila.

A fila `inspecao.mensagens-mortas` é quorum, não tem consumidor e é ligada com `#`: toda mensagem morta tem pelo menos esse destino. Sem nenhuma ligação que combine com a chave, o broker descartaria a mensagem morta em silêncio.

Para aplicar uma mudança do `definicoes.json` num ambiente que já existe, recrie o container do RabbitMQ, que importa o arquivo ao subir. As mensagens ficam no volume:

```sh
docker compose up --detach --wait --force-recreate rabbitmq
```

Isso atualiza as policies e cria o que falta. Uma fila que já existe mantém os argumentos com que foi criada. O `consumer-timeout` é lido quando o consumidor se conecta: se ele mudar, rode depois `docker compose restart processador`.

## Publicação

- Toda mensagem é publicada no exchange `fiapx.eventos` com a chave de roteamento igual ao `tipo` do envelope, usando o endereço AMQP 1.0 `/exchanges/fiapx.eventos/<tipo>`.
- A mensagem é durável, tem `message-id` igual ao `idEvento` e `content-type` igual a `application/json`.
- A propriedade de aplicação `traceparent`, no formato do W3C Trace Context, continua o rastro do vídeo no serviço que consome ([ADR 0022](adr/0022-rastreamento-com-opentelemetry-e-jaeger.md)). É opcional: sem ela, a mensagem é tratada do mesmo jeito, num rastro novo.
- Só o resultado `accepted` do broker conta como publicada. `released` (não chegou a nenhuma fila) e `rejected` são falhas: o serviço de vídeos mantém o evento pendente na outbox, e o processador devolve a mensagem de entrada marcando falha.

## Envelope

Toda mensagem tem o mesmo envelope, em JSON:

```json
{
  "idEvento": "0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f",
  "tipo": "video.enviado",
  "versao": 1,
  "ocorridoEm": "2026-12-14T18:30:00Z",
  "dados": { }
}
```

- `tipo` é igual à chave de roteamento.
- `versao` muda só em mudanças incompatíveis; campos novos opcionais não mudam a versão, e o consumidor ignora campos que não conhece.

## Mensagens

### `video.enviado`

Publicada pelo serviço de vídeos, pela outbox, quando o vídeo é aceito. É o pedido de processamento.

| Campo | Tipo | Descrição |
|---|---|---|
| `idVideo` | UUID | Vídeo a processar |
| `chaveObjetoVideo` | texto | Localização do vídeo original no armazenamento de objetos |

### `video.processando`

Publicada pelo processador ao começar uma tentativa.

| Campo | Tipo | Descrição |
|---|---|---|
| `idVideo` | UUID | Vídeo em processamento |
| `tentativa` | inteiro | Número da tentativa, vindo do contador de entregas com falha do broker (anotação `x-delivery-count` + 1; a anotação não vem na primeira entrega, que conta como tentativa 1) |

### `video.processado`

Publicada pelo processador quando o zip foi gravado.

| Campo | Tipo | Descrição |
|---|---|---|
| `idVideo` | UUID | Vídeo processado |
| `chaveObjetoZip` | texto | Localização do zip no armazenamento de objetos |
| `quantidadeFrames` | inteiro | Quantidade de PNGs no zip |
| `tamanhoZipBytes` | inteiro | Tamanho do zip |
| `tentativa` | inteiro | Número da tentativa |

### `video.falhou`

Publicada pelo processador em **falha permanente**, que não adianta repetir.

| Campo | Tipo | Descrição |
|---|---|---|
| `idVideo` | UUID | Vídeo que falhou |
| `codigoMotivo` | texto | Um dos códigos abaixo |
| `tentativa` | inteiro | Número da tentativa |

| `codigoMotivo` | Quando | Origem |
|---|---|---|
| `VIDEO_ILEGIVEL` | O `ffprobe` não reconhece o arquivo como vídeo, o arquivo só tem áudio ou nenhum frame sai dele | `video.falhou` |
| `FORMATO_NAO_PERMITIDO` | O formato real do arquivo não está na lista de formatos permitidos | `video.falhou` |
| `DURACAO_EXCEDIDA` | O vídeo, arredondado para o segundo, passa da duração máxima | `video.falhou` |
| `FALHA_PROCESSAMENTO` | Falhas temporárias ou quedas do processador que esgotaram as tentativas, ou vídeo original ausente no armazenamento | Mensagem morta de `video.enviado` |

O serviço de vídeos traduz o código numa mensagem amigável para o usuário; a saída do ffmpeg nunca sai do processador, só vai para o log dele.

### `notificacao.solicitada`

Publicada pelo serviço de vídeos, pela outbox, quando confirma a transição para `CONCLUIDO` ou `ERRO`.

| Campo | Tipo | Descrição |
|---|---|---|
| `idVideo` | UUID | Vídeo finalizado; chave da idempotência da notificação |
| `email` | texto | E-mail do dono, guardado no envio a partir do token |
| `nomeUsuario` | texto | Para a saudação do e-mail |
| `nomeArquivo` | texto | Para o usuário saber de qual vídeo se trata |
| `status` | texto | `CONCLUIDO` ou `ERRO`. Ausente nos pedidos gravados antes do RL19, que são todos de erro |
| `quantidadeFrames` | inteiro | Só em `CONCLUIDO` |
| `disponivelAte` | data e hora (UTC) | Só em `CONCLUIDO`: até quando o zip pode ser baixado |
| `mensagem` | texto | Só em `ERRO`: mensagem amigável do erro |

Ao atualizar, o serviço de notificação sobe **antes** do serviço de vídeos: a versão antiga exige `mensagem` e descartaria os pedidos de `CONCLUIDO`.

### `senha-nova.solicitada`

Publicada pelo serviço de autenticação quando alguém pede uma senha nova e existe conta com o e-mail (RL20). Sai direto para a fila, sem outbox: a outbox guardaria o link em texto no banco. Se a publicação falhar, a rota responde `503` e a pessoa pede de novo ([ADR 0020](adr/0020-recuperacao-de-senha-por-link.md)).

| Campo | Tipo | Descrição |
|---|---|---|
| `idPedido` | UUID | Identifica o pedido; chave da idempotência do e-mail |
| `email` | texto | E-mail do cadastro |
| `nomeUsuario` | texto | Para a saudação e para lembrar com que nome entrar |
| `link` | texto | Endereço da página com o código. **Dá acesso à conta até vencer ou ser usado: nunca vai para o log** |
| `expiraEm` | data e hora (UTC) | Até quando o link vale |

### Mensagem morta de `video.enviado`

Não é um evento novo: é a própria mensagem `video.enviado` que esgotou as tentativas ou foi descartada pelo processador. O serviço de vídeos a recebe em `videos.mensagens-mortas` e marca o vídeo como `ERRO` com `codigoMotivo` igual a `FALHA_PROCESSAMENTO`. Se o vídeo já estiver num status final, nada muda.

Uma falha permanente **não** passa por aqui: depois que o broker aceita o `video.falhou`, o processador confirma a mensagem de entrada. Se ele a descartasse, a mensagem morta chegaria por outra fila, às vezes antes do `video.falhou`, e o usuário veria a mensagem genérica em vez do motivo real.

## Como cada consumidor responde a uma mensagem

| Situação | Resposta (`rabbitmq-amqp-go-client`) | Efeito |
|---|---|---|
| Trabalho concluído e resultado gravado, ou falha permanente com o `video.falhou` aceito pelo broker | `Accept` | O broker apaga a mensagem |
| Falha temporária (armazenamento ou SMTP indisponível, ffmpeg acima do tempo máximo, publicação não aceita) | `RequeueWithAnnotationsAndDeliveryFailed` com falha marcada | Conta para o limite; a reentrega espera |
| JSON inválido, `versao` desconhecida ou vídeo original ausente no armazenamento | `Discard` | Vai direto para as mensagens mortas |
| Queda do consumidor sem responder | — | Conta para o limite, como uma falha |

- **Nunca use `Requeue` simples:** essa devolução não conta para o limite de entregas e repetiria uma mensagem problemática para sempre (a cada 30 s, por causa da espera embutida). O mesmo vale para o estouro do tempo de consumo: o broker libera a entrega sem contar, por isso o tempo máximo do ffmpeg (5 min) e o do tratamento inteiro no processador (9 min) são menores que ele.
- Responder só depois de terminar o trabalho e gravar o resultado.
- Todo consumidor é idempotente: a mesma mensagem pode chegar mais de uma vez.
- O processador e o serviço de notificação consomem uma mensagem por vez (crédito de 1 no link).
- O serviço de notificação trata cada pedido em até 30 s, dos quais até 20 s de SMTP. Pedido sem um campo obrigatório ou com e-mail inválido é descartado; qualquer falha do SMTP, até uma recusa definitiva, é repetida até o limite e depois fica em `inspecao.mensagens-mortas`.
- O serviço de vídeos aplica a máquina de estados: descarta eventos que fariam o status voltar e aceita pular o `PROCESSANDO`.

---

<kbd>[⬅ Voltar ao README](../README.md)</kbd>
