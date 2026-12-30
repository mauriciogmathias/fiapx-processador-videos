<kbd>[⬅ Voltar ao README](../README.md)</kbd>

# Contratos entre os microsserviços

O que cada serviço promete aos outros: as filas, as mensagens, a API e os dados que cada um guarda. Quem mudar algo daqui atualiza este documento no mesmo PR.

Serviços: **Autenticação**, **Vídeos**, **Processador** e **Notificação**. O papel de cada um está no [README](../README.md#microsserviços), e o porquê deste desenho, na [RFC-002](rfc/RFC-002-mensageria-sem-perda-de-pedidos.md).

1. [Regras gerais](#1-regras-gerais)
2. [Convenções de nomes](#2-convenções-de-nomes)
3. [Envelope](#3-envelope)
4. [Filas](#4-filas)
5. [Mensagens](#5-mensagens)
6. [Resposta de cada consumidor](#6-resposta-de-cada-consumidor)
7. [API REST](#7-api-rest)
8. [O que cada serviço guarda](#8-o-que-cada-serviço-guarda)
9. [Mudanças](#9-mudanças)

## 1. Regras gerais

- **Nenhum serviço acessa o banco de outro.** O que um precisa saber do outro chega numa mensagem.
- **Entre serviços, só mensagens. Da página para os serviços, REST.** Nenhum serviço chama outro por HTTP.
- **Entrega "pelo menos uma vez".** A mesma mensagem pode chegar mais de uma vez, então todo consumidor é idempotente ([ADR-004](adr/ADR-004-maquina-de-estados-e-idempotencia.md)).
- **Gravar e publicar juntos.** O serviço de vídeos grava o evento na mesma transação do vídeo (outbox) e o publica depois. A única exceção do sistema é o pedido de senha nova, que sai direto para a fila.
- **Só conta como publicada a mensagem que o RabbitMQ aceitou** (`accepted`). `released`, que não chegou a nenhuma fila, e `rejected` são falhas: o evento continua pendente na outbox, e o processador devolve a mensagem de entrada marcando falha.
- **Falha permanente vira `video.falhou`; falha temporária vira nova tentativa.** Esgotadas as tentativas, ou sem o vídeo original no armazenamento, a mensagem vai para as mensagens mortas, e o vídeo vira `ERRO`.
- **O rastro viaja com a mensagem.** A propriedade `traceparent`, no formato W3C Trace Context, continua a linha do tempo do vídeo no serviço seguinte ([ADR-007](adr/ADR-007-observabilidade.md)). É opcional: sem ela, a mensagem é tratada do mesmo jeito.

## 2. Convenções de nomes

| O quê | Convenção | Exemplo |
|---|---|---|
| Fila | `<serviço que consome>.<propósito>`, com hífens | `processador.videos-enviados` |
| Mensagem (`tipo`) | `<assunto>.<o que aconteceu>`, em português, sem acento. É igual à chave de roteamento | `video.processado` |
| Campo JSON | camelCase, em português, sem acento; datas em RFC 3339 (UTC) | `quantidadeFrames` |
| Status e motivo de erro | MAIÚSCULAS, com `_` | `CONCLUIDO`, `VIDEO_ILEGIVEL` |
| Rota REST | `/api/<serviço>/...`, em hífens | `/api/autenticacao/nova-senha` |
| Tabela e coluna | snake_case, tabela no plural | `notificacoes_enviadas` |

## 3. Envelope

Toda mensagem tem o mesmo formato; só `dados` muda por tipo:

```json
{
  "idEvento": "0193f0d4-1a2b-7c3d-8e4f-5a6b7c8d9e0f",
  "tipo": "video.enviado",
  "versao": 1,
  "ocorridoEm": "2026-12-14T18:30:00Z",
  "dados": { }
}
```

- `versao` muda só em mudanças incompatíveis. Campos novos opcionais não a mudam, e o consumidor ignora campos que não conhece.
- A mensagem é durável, com `message-id` igual ao `idEvento` e `content-type` igual a `application/json`.

## 4. Filas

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

| Fila | Publica | Consome | Mensagens |
|---|---|---|---|
| `processador.videos-enviados` | Vídeos | Processador | `video.enviado` |
| `videos.eventos-status` | Processador | Vídeos | `video.processando`, `video.processado`, `video.falhou` |
| `notificacao.pedidos` | Vídeos e Autenticação | Notificação | `notificacao.solicitada`, `senha-nova.solicitada` |
| `videos.mensagens-mortas` | RabbitMQ | Vídeos | `video.enviado` morto: o vídeo vira `ERRO` |
| `inspecao.mensagens-mortas` | RabbitMQ | Ninguém | Todas as mensagens mortas, guardadas para inspeção |

Todas são filas quorum, ligadas a dois exchanges do tipo topic: `fiapx.eventos` e, para as mortas, `fiapx.mensagens-mortas`. Tudo é criado a partir de [`infra/mensageria/definicoes.json`](../infra/mensageria/definicoes.json) quando o RabbitMQ sobe; os serviços não declaram filas.

**Regras das filas com consumidor:**

| Regra | Valor | Por quê |
|---|---|---|
| Limite de entregas (`delivery-limit`) | `3` no processador, `10` em `videos.eventos-status` e `notificacao.pedidos`, `7` em `videos.mensagens-mortas` | Explicado abaixo |
| Espera (`delayed-retry-type`, `-min` e `-max`) | `all`, de 30 s a 5 min | Cresce com o número de falhas: 30 s, 60 s, 90 s |
| Destino das mortas (`dead-letter-exchange`) | `fiapx.mensagens-mortas` | Nada é descartado em silêncio |
| `dead-letter-strategy` e `overflow` | `at-least-once` e `reject-publish` | A mensagem não se perde nem no caminho para as mortas |
| Tempo de consumo (`consumer-timeout`) | 10 min, só no processador | Maior que o tempo máximo do ffmpeg (5 min), cobrindo também o download e o envio do zip |

- **Limite 3, no processador:** são até 4 entregas, a primeira e 3 novas tentativas.
- **Limite 10, no status e nos avisos:** cobre cerca de 27 min de banco ou servidor de e-mail fora do ar. Com 3, o resultado se perderia em 3 min, e o vídeo ficaria em `PROCESSANDO` para sempre.
- **Limite 7, nas mensagens mortas:** a mensagem chega com a contagem herdada da fila de origem, até 4. Assim ainda sobram pelo menos 3 tentativas. Se elas também falharem, a mensagem vai só para a inspeção.

As regras ficam em *policies*, uma por fila, e mudam sem apagar a fila. Nunca as defina também como argumento (`x-...`), que pode anular a policy. Para aplicar uma mudança num ambiente que já existe:

```sh
docker compose up --detach --wait --force-recreate rabbitmq
```

O tempo de consumo só é lido quando o consumidor se conecta: se ele mudar, rode depois `docker compose restart processador`.

## 5. Mensagens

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

Publicada pelo serviço de autenticação quando alguém pede uma senha nova e existe conta com o e-mail (RL20). Sai direto para a fila, sem outbox: a outbox guardaria o link em texto no banco. Se a publicação falhar, a rota responde `503` e a pessoa pede de novo ([RFC-001](rfc/RFC-001-estrategia-autenticacao.md)).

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

## 6. Resposta de cada consumidor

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

O que o serviço de vídeos faz com cada evento, conforme o status do vídeo, está no [Ciclo do vídeo](../README.md#ciclo-do-vídeo).

## 7. API REST

| Serviço | Prefixo | Quem chama | Contrato |
|---|---|---|---|
| Autenticação | `/api/autenticacao` | Qualquer pessoa, sem token | [`api-autenticacao.yaml`](api-autenticacao.yaml) |
| Vídeos | `/api/videos` | O usuário, com o token. O download usa o token que vem no link | [`api-videos.yaml`](api-videos.yaml) |

O processador e a notificação não têm API. As rotas, os erros e as convenções estão no [README](../README.md#api), junto com o link para ver os contratos no Swagger UI.

O token é um JWT emitido pela autenticação. O serviço de vídeos usa `sub` como dono do vídeo e guarda `nomeUsuario` e `email` para o aviso ([campos do token](../README.md#autenticação-e-segurança)).

## 8. O que cada serviço guarda

| Serviço | Onde | Dados próprios | Cópias recebidas de outro serviço |
|---|---|---|---|
| Autenticação | PostgreSQL, schema `autenticacao` | Contas e pedidos de senha nova | — |
| Vídeos | PostgreSQL, schema `videos`; Redis; SeaweedFS | Vídeos, eventos a publicar, cache da lista e arquivos | Nome de usuário e e-mail do dono, vindos do token |
| Processador | Só o SeaweedFS | O zip de cada vídeo | — |
| Notificação | PostgreSQL, schema `notificacao` | Identificador e data de cada aviso enviado | —, o e-mail chega na mensagem e não é gravado |

O diagrama com todas as colunas está no [Modelo de dados](../README.md#modelo-de-dados). Cada serviço entra com um usuário de banco próprio (`usuario_autenticacao`, `usuario_videos` e `usuario_notificacao`), com permissão só no seu schema. Todas as datas são `timestamptz`, em UTC, e cada schema tem uma tabela `migracoes_aplicadas`.

### Regras das tabelas

| Item | Regra |
|---|---|
| `usuarios.nome_usuario` e `usuarios.email` | Únicos. O e-mail não diferencia maiúsculas |
| `usuarios.hash_senha` | `pbkdf2-sha256$600000$<salt em base64>$<hash em base64>` |
| `recuperacoes_senha` | No máximo um pedido por usuário. Só o hash do código é gravado, e usar o link apaga a linha |
| `videos.status` | `CHECK` com os quatro valores. A ordem entre eles é regra do domínio |
| `videos.codigo_motivo_erro` | Um dos códigos de [`video.falhou`](#videofalhou). A mensagem mostrada ao usuário é derivada dele |
| `disponivelAte` e `arquivoExpirado`, na API | Derivados: `finalizado_em` mais o prazo de retenção, e `arquivos_expirados_em` preenchido |
| Índice único `(id_usuario, codigo_envio)` | Um só vídeo quando o envio é repetido. Aceita vários vídeos sem código |
| Índice `(id_usuario, recebido_em DESC)` | Listagem do usuário |
| Índices parciais em `finalizado_em` e em `outbox.criado_em` | Busca da limpeza periódica e dos eventos pendentes |
| `outbox` | Várias réplicas publicam sem disputar as mesmas linhas (`FOR UPDATE SKIP LOCKED`). As publicadas são apagadas depois do prazo de retenção |
| `notificacoes_enviadas` | A linha é inserida antes do envio e confirmada só depois dele, na mesma transação: duas réplicas nunca enviam o mesmo aviso |

### Cache no Redis

| Chave | Conteúdo | Validade |
|---|---|---|
| `videos:listagem:<idUsuario>:versao` | A versão atual da listagem do usuário, um número que começa em 0 | Sem validade; sobe a cada mudança nos vídeos do usuário (envio, status, exclusão do original, expiração) |
| `videos:listagem:<idUsuario>:<versao>` | A listagem do usuário naquela versão, em JSON | 60 segundos |

A invalidação sobe a versão em vez de apagar a chave: uma consulta que leu o banco antes da mudança grava a listagem antiga na versão velha, que ninguém mais lê. Apagar a chave deixaria essa listagem antiga valendo até o fim da validade, o que o teste ponta a ponta mostrou acontecer logo depois de um evento de status. A validade curta continua como rede de segurança: mesmo se uma invalidação falhar, a lista se corrige sozinha em até 1 minuto. Se o Redis estiver fora do ar, o serviço lê direto do PostgreSQL.

### Arquivos no SeaweedFS

Um bucket, `fiapx-arquivos`, com dois prefixos:

| Prefixo | Chave | Quem grava | Quem lê | Quem apaga |
|---|---|---|---|---|
| `videos/` | `videos/<idVideo><extensao>` (ex.: `videos/0193...7f30.mp4`) | Serviço de vídeos | Processador | Serviço de vídeos: na conclusão ou pela limpeza periódica |
| `zips/` | `zips/<idVideo>.zip` | Processador | Serviço de vídeos, no download | Serviço de vídeos, pela limpeza periódica |

As chaves usam sempre o identificador do vídeo, nunca o nome do arquivo enviado. Um objeto em `videos/` sem registro no banco, mais antigo que a margem de segurança, é órfão e é apagado pela limpeza periódica.

## 9. Mudanças

| Data | Mudança |
|---|---|
| 14/12/2026 | Primeira versão |
| 20/12/2026 | O limite de entregas de `videos.eventos-status` sobe de 3 para 10 |
| 21/12/2026 | Uma falha permanente publica `video.falhou` e confirma a mensagem, sem passar pelas mensagens mortas |
| 22/12/2026 | As regras das filas passam a ser *policies*. O limite de entregas de `notificacao.pedidos` sobe de 3 para 10. `notificacao.solicitada` avisa também o vídeo pronto (RL19). Entra `senha-nova.solicitada` (RL20). O cadastro já devolve o token |
| 23/12/2026 | Entra a propriedade `traceparent` nas mensagens (RL21). O tempo máximo do ffmpeg sobe de 3 para 5 min |
| 28/12/2026 | O envio aceita o cabeçalho `Codigo-Envio`, e repetir o mesmo código não cria outro vídeo |

---

<kbd>[⬅ Voltar ao README](../README.md)</kbd>
