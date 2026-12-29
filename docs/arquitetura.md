<kbd>[⬅ Voltar ao README](../README.md)</kbd>

[Requisitos](requisitos.md) · **Arquitetura** · [Fluxos](fluxos.md) · [API](api.md) · [Eventos](eventos.md) · [Banco de dados](banco-de-dados.md) · [Decisões](adr/README.md)

# Arquitetura

Como o sistema é por fora e por dentro, em três níveis do modelo C4: contexto, containers e componentes.

- [Em um parágrafo](#em-um-parágrafo)
- [Quem usa o sistema](#quem-usa-o-sistema)
- [As partes que rodam](#as-partes-que-rodam)
- [Por dentro de cada serviço](#por-dentro-de-cada-serviço)
- [Onde ele roda](#onde-ele-roda)
- [Métricas](#métricas)

## Em um parágrafo

O usuário envia vídeos pela página web. O **serviço de vídeos** grava cada vídeo no armazenamento de objetos (SeaweedFS), registra o status `RECEBIDO` e publica um evento pela outbox. Uma das réplicas do **processador** consome o evento, extrai 1 frame por segundo com o ffmpeg, grava o zip e publica o resultado. O serviço de vídeos atualiza o status para `CONCLUIDO` ou `ERRO` e pede ao **serviço de notificação** que avise o dono por e-mail. O **serviço de autenticação** cadastra os usuários, emite o token que o serviço de vídeos valida e pede o e-mail com o link de senha nova.

## Quem usa o sistema

```mermaid
flowchart TB
    usuario(["Usuário<br/>envia vídeos, acompanha o status e baixa os zips"])
    operacao(["Equipe de operação<br/>acompanha métricas e painéis"])
    sistema["FIAP X — Processador de Vídeos<br/>extrai 1 frame por segundo de cada vídeo e gera um zip"]
    smtp["Servidor SMTP<br/>Mailpit na demonstração"]

    usuario -->|"usa pelo navegador"| sistema
    operacao -->|"consulta os painéis"| sistema
    sistema -->|"envia os e-mails de aviso"| smtp
    smtp -->|"entrega o e-mail"| usuario
```

| Elemento | Papel | Requisitos |
|---|---|---|
| Usuário | Cadastra-se, faz login, envia vídeos, acompanha o status e baixa os zips | RF01, RF03, RF06, RF07 |
| Equipe de operação | Acompanha vídeos por status, tempo de processamento, tamanho da fila, erros e o caminho de cada vídeo pelos serviços | RL12, RL21 |
| Servidor SMTP | Entrega os e-mails de vídeo pronto, de erro e de senha nova. Na demonstração, o Mailpit captura e exibe as mensagens | RF08, RL10, RL19, RL20 |

## As partes que rodam

```mermaid
flowchart TB
    usuario(["Usuário"])
    smtp["Servidor SMTP<br/>Mailpit na demonstração"]

    subgraph sistema ["FIAP X — Processador de Vídeos"]
        pagina["Página web<br/>HTML, CSS e JS puros"]
        nginx["nginx<br/>proxy reverso e API Gateway"]
        autenticacao["Serviço de Autenticação<br/>Go"]
        videos["Serviço de Vídeos<br/>Go"]
        processador["Processador<br/>Go + ffmpeg, N réplicas"]
        notificacao["Serviço de Notificação<br/>Go"]
        postgres[("PostgreSQL<br/>um schema por serviço")]
        redis[("Redis<br/>cache da listagem")]
        rabbitmq{{"RabbitMQ<br/>filas quorum"}}
        armazenamento[("Armazenamento de objetos<br/>SeaweedFS, API S3")]
        prometheus["Prometheus"]
        grafana["Grafana"]
        jaeger["Jaeger"]
        escalador["KEDA<br/>escala automática"]
    end

    usuario -->|"abre no navegador"| pagina
    pagina -->|"HTTP: JSON e upload"| nginx
    nginx -->|"cadastro, login e senha nova"| autenticacao
    nginx -->|"envio, status e download"| videos
    autenticacao --> postgres
    autenticacao -->|"pedido do link de senha nova"| rabbitmq
    videos --> postgres
    videos --> redis
    videos --> armazenamento
    videos -->|"publica pela outbox e consome status"| rabbitmq
    rabbitmq -->|"vídeo enviado"| processador
    processador -->|"eventos de status"| rabbitmq
    processador --> armazenamento
    rabbitmq -->|"pedido de notificação"| notificacao
    notificacao --> postgres
    notificacao --> smtp
    escalador -.->|"ajusta réplicas"| processador
    prometheus -.->|"coleta métricas"| autenticacao
    prometheus -.-> videos
    prometheus -.-> processador
    prometheus -.-> notificacao
    grafana -.->|"consulta"| prometheus
    autenticacao -.->|"envia rastros"| jaeger
    videos -.-> jaeger
    processador -.-> jaeger
    notificacao -.-> jaeger
```

| Container | Responsabilidade | Tecnologia | Réplicas |
|---|---|---|---|
| Página web | Cadastro, login, envio com progresso, lista de status e download | HTML, CSS e JavaScript puros, servidos pelo nginx | — |
| nginx | Ponto de entrada único: serve a página, encaminha as rotas, aplica limite de tamanho, timeouts, `Content-Security-Policy` e limite de tentativas de login | nginx, imagem oficial ([ADR 0008](adr/0008-nginx-como-proxy-reverso.md)) | 1 |
| Serviço de Autenticação | Cadastro, login, emissão do token assinado e link de senha nova | Go, PBKDF2, Ed25519 | 1 no compose; 2 no Kubernetes |
| Serviço de Vídeos | Recebe os vídeos, guarda o status, aplica a máquina de estados, publica eventos pela outbox, gera os links de download, pede a notificação do resultado e faz a limpeza periódica | Go | 1 no compose; 2 no Kubernetes |
| Processador | Consome os vídeos da fila, confere com o `ffprobe`, extrai os frames com o `ffmpeg`, gera o zip e publica o resultado | Go + ffmpeg | 2 no compose; de 1 a 3 no Kubernetes, com escala automática |
| Serviço de Notificação | Envia os e-mails, cada um uma única vez: vídeo pronto, erro no vídeo e link de senha nova | Go, `net/smtp` | 1 |
| PostgreSQL | Usuários, vídeos, outbox e notificações enviadas, cada serviço no próprio schema e com o próprio usuário de banco | PostgreSQL | 1 |
| Redis | Cache da listagem de status | Redis | 1 |
| RabbitMQ | Filas duráveis entre os serviços, com espera antes de cada nova tentativa e fila de mensagens mortas | RabbitMQ 4.4, filas quorum, protocolo AMQP 1.0 ([ADR 0018](adr/0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md)) | 1 |
| Armazenamento de objetos | Vídeos originais e zips, compartilhados entre as réplicas | SeaweedFS, acessado pela API S3 ([ADR 0017](adr/0017-armazenamento-de-objetos-seaweedfs.md)) | 1 |
| Prometheus e Grafana | Coleta das métricas de cada serviço e painéis | Prometheus, Grafana | 1 |
| Jaeger | Recebe os rastros dos serviços e mostra a linha do tempo de cada vídeo | Jaeger, protocolo OTLP ([ADR 0022](adr/0022-rastreamento-com-opentelemetry-e-jaeger.md)) | 1 |
| KEDA | Lê o tamanho da fila e ajusta as réplicas do processador; só no Kubernetes | KEDA ([ADR 0023](adr/0023-escala-automatica-com-keda.md)) | 1 |

O processador não tem banco nem dados do usuário: recebe só o identificador do vídeo e a localização do arquivo, o que permite escalá-lo livremente.

## Por dentro de cada serviço

Todos os serviços seguem a mesma Clean Architecture: os adaptadores de entrada chamam os casos de uso; os casos de uso aplicam as regras do domínio e definem as interfaces de que precisam (na autenticação, as dos repositórios ficam no domínio); os adaptadores de saída implementam essas interfaces com a tecnologia concreta. As dependências apontam sempre para dentro.

### Serviço de Vídeos

```mermaid
flowchart LR
    subgraph entrada ["Adaptadores de entrada"]
        rotasHttp["Rotas HTTP<br/>envio, listagem, link e download"]
        middlewareToken["Validação do token Ed25519"]
        consumidores["Consumidores<br/>eventos de status e mensagens mortas"]
        rotinas["Rotinas periódicas<br/>publicador da outbox e limpeza"]
    end
    subgraph casosdeuso ["Casos de uso"]
        enviar["ReceberVideo"]
        listar["ListarVideos"]
        gerarLink["GerarLinkDownload"]
        baixar["BaixarArquivo"]
        atualizar["AtualizarStatusVideo"]
        publicar["PublicarEventosPendentes"]
        limpar["AplicarRetencao"]
        interfaces["Interfaces<br/>repositório, armazenamento,<br/>publicador e assinador de links"]
    end
    subgraph dominio ["Domínio"]
        video["Video<br/>máquina de estados"]
    end
    subgraph saida ["Adaptadores de saída"]
        repositorio["Repositório PostgreSQL<br/>vídeos e outbox"]
        armazenamento["Armazenamento S3"]
        cache["Repositório com cache<br/>Redis, na frente do PostgreSQL"]
        publicador["Publicador RabbitMQ<br/>com confirmação"]
        assinador["Assinador de links HMAC"]
    end

    entrada --> casosdeuso
    casosdeuso --> dominio
    saida -.->|"implementam"| interfaces
```

### Processador

```mermaid
flowchart LR
    subgraph entrada ["Adaptadores de entrada"]
        consumidor["Consumidor da fila de vídeos<br/>uma mensagem por vez"]
        desligamento["Desligamento gracioso<br/>SIGTERM"]
    end
    subgraph casosdeuso ["Casos de uso"]
        processar["ProcessarVideo"]
        interfaces["Interfaces<br/>armazenamento, analisador de vídeo,<br/>extrator de frames, compactador e publicador"]
    end
    subgraph dominio ["Domínio"]
        regras["Regras<br/>duração máxima, tempo máximo do ffmpeg,<br/>falha temporária ou permanente"]
    end
    subgraph saida ["Adaptadores de saída"]
        armazenamento["Armazenamento S3"]
        ffprobe["Analisador com ffprobe<br/>os/exec"]
        ffmpeg["Extrator com ffmpeg<br/>os/exec"]
        compactador["Compactador<br/>archive/zip, sem recompressão"]
        publicador["Publicador RabbitMQ<br/>com confirmação"]
    end

    entrada --> casosdeuso
    casosdeuso --> dominio
    saida -.->|"implementam"| interfaces
```

### Serviço de Autenticação

```mermaid
flowchart LR
    subgraph entrada ["Adaptadores de entrada"]
        rotasHttp["Rotas HTTP<br/>cadastro, login e senha nova"]
    end
    subgraph casosdeuso ["Casos de uso"]
        cadastrar["CadastrarUsuario"]
        autenticar["AutenticarUsuario"]
        pedirRecuperacao["PedirRecuperacaoSenha"]
        redefinir["RedefinirSenha"]
        interfaces["Interfaces<br/>repositórios, serviço de senhas,<br/>emissor de token e publicador do link"]
    end
    subgraph dominio ["Domínio"]
        usuario["Usuario<br/>nome de usuário, e-mail e senha"]
        recuperacao["RecuperacaoSenha<br/>hash do código e validade"]
    end
    subgraph saida ["Adaptadores de saída"]
        repositorio["Repositórios PostgreSQL"]
        publicador["Publicador do link<br/>RabbitMQ"]
        hash["Hash PBKDF2-HMAC-SHA256"]
        emissor["Emissor de token Ed25519"]
    end

    entrada --> casosdeuso
    casosdeuso --> dominio
    saida -.->|"implementam"| interfaces
```

### Serviço de Notificação

```mermaid
flowchart LR
    subgraph entrada ["Adaptadores de entrada"]
        consumidor["Consumidor dos pedidos de notificação"]
    end
    subgraph casosdeuso ["Casos de uso"]
        notificar["EnviarNotificacao"]
        interfaces["Interfaces<br/>registro de notificações e enviador de e-mail"]
    end
    subgraph dominio ["Domínio"]
        notificacao["NotificacaoVideo e NotificacaoSenha<br/>um e-mail por aviso"]
    end
    subgraph saida ["Adaptadores de saída"]
        registro["Registro PostgreSQL"]
        enviador["Enviador SMTP<br/>net/smtp"]
    end

    entrada --> casosdeuso
    casosdeuso --> dominio
    saida -.->|"implementam"| interfaces
```

Em todos os serviços, a pasta `cmd/` só monta as dependências e inicia o serviço, e cada serviço expõe uma rota de métricas para o Prometheus. Os adaptadores também descrevem o seu trabalho em trechos de rastro, enviados ao Jaeger.

## Onde ele roda

| Ambiente | Uso | Como roda |
|---|---|---|
| Docker Compose | Desenvolvimento do dia a dia | `compose.yaml` na raiz, todos os containers numa máquina, com dois processadores |
| Kubernetes local (kind) | Demonstração e entrega | Manifestos em `infra/kubernetes/`, com escala automática do processador |

Detalhes em [ADR 0015](adr/0015-docker-compose-e-kubernetes-local.md).

## Métricas

Cada serviço entrega as suas métricas em `GET /metricas`, no formato de texto 0.0.4 do Prometheus, só na rede interna ([ADR 0021](adr/0021-metricas-com-prometheus-e-grafana.md)). O Prometheus coleta a cada 10 segundos, e o painel do Grafana (`infra/monitoramento/grafana/paineis/visao-geral.json`) usa estes nomes: mudar um deles exige mudar o painel no mesmo PR.

| Métrica | Tipo | Serviço | Rótulos | Mostra |
|---|---|---|---|---|
| `fiapx_videos` | medidor | vídeos | `status`: os quatro status do vídeo | Vídeos guardados em cada status, lidos do banco |
| `fiapx_eventos_pendentes` | medidor | vídeos | nenhum | Eventos da outbox que o RabbitMQ ainda não aceitou (RF05) |
| `fiapx_processamento_duracao_segundos` | histograma | processador | `resultado`: `concluido`, `recusado`, `sem_original` ou `falha_temporaria` | Duração e quantidade de tentativas de processar um vídeo |
| `fiapx_processamentos_em_andamento` | medidor | processador | nenhum | Vídeos em processamento agora |
| `fiapx_notificacoes_total` | contador | notificação | `tipo`: `notificacao.solicitada` ou `senha-nova.solicitada`; `resultado`: `enviada`, `repetida`, `invalida` ou `falha_temporaria` | Pedidos de e-mail tratados (RF08) |
| `fiapx_http_requisicao_duracao_segundos` | histograma | autenticação e vídeos | `rota`: padrão da rota, como `GET /api/videos/{idVideo}`; `status`: código HTTP | Duração e quantidade de requisições. Cada combinação só aparece depois da primeira ocorrência |
| `fiapx_http_respostas_total` | contador | autenticação e vídeos | `classe`: `2xx`, `3xx`, `4xx` ou `5xx` | Respostas por tipo. Começa em zero, então mostra até a primeira falha |

- **Vídeos e eventos pendentes** vêm do banco, então todas as réplicas mostram os mesmos números. Nas consultas, use `max`, e não `sum`. Com o banco fora do ar, elas somem da coleta e as outras continuam.
- **Rótulos** têm sempre um conjunto pequeno de valores. Identificador de vídeo, nome de usuário, e-mail e nome de arquivo nunca aparecem em uma métrica.
- **Rota `nao identificada`:** pedidos recusados antes de chegar a uma rota, como os sem token válido. Uma rota que não existe aparece como `/`.
- **Filas:** o próprio RabbitMQ informa o tamanho e os consumidores de cada uma, como `rabbitmq_detailed_queue_messages{queue="processador.videos-enviados"}`.

---

<kbd>[⬅ Voltar ao README](../README.md)</kbd>
