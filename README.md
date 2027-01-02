# FIAP X — Processador de Vídeos

[![Quality Gate](https://sonarcloud.io/api/project_badges/measure?project=mauriciogmathias_fiapx-processador-videos&metric=alert_status)](https://sonarcloud.io/summary/overall?id=mauriciogmathias_fiapx-processador-videos&branch=main)
[![Publicação](https://github.com/mauriciogmathias/fiapx-processador-videos/actions/workflows/publicacao.yaml/badge.svg?branch=main)](https://github.com/mauriciogmathias/fiapx-processador-videos/actions/workflows/publicacao.yaml)

Sistema de processamento de vídeos desenvolvido para o Hackathon da Fase 5 da pós-graduação FIAP SOAT. O usuário envia um ou mais vídeos e recebe, para cada um, um `.zip` com **uma imagem por segundo**. Ele acompanha o status na página e recebe um e-mail quando o vídeo fica pronto ou falha.

O projeto parte de um protótipo monolítico, de um arquivo só, e o reconstrói em **quatro microsserviços em Go**, ligados por **RabbitMQ** e executados em **Docker Compose** ou **Kubernetes**, com escala automática e sem perder pedidos em picos.

![Página "Meus vídeos", com vídeos em cada status](docs/imagens/videos.png)

Para rodar na sua máquina, vá direto ao [passo a passo](#como-executar).

## Índice

- [A solução](#a-solução)
  - [Microsserviços](#microsserviços)
  - [Diagrama geral](#diagrama-geral)
  - [Por que esta divisão](#por-que-esta-divisão)
  - [O que mudou em relação ao protótipo](#o-que-mudou-em-relação-ao-protótipo)
  - [Tecnologias](#tecnologias)
  - [Caminho feliz](#caminho-feliz)
  - [Outros fluxos](#outros-fluxos)
  - [Ciclo do vídeo](#ciclo-do-vídeo)
  - [Garantias](#garantias)
  - [Escala automática](#escala-automática)
  - [Qualidade: testes, cobertura e SonarQube](#qualidade-testes-cobertura-e-sonarqube)
  - [CI/CD](#cicd)
  - [Requisitos levantados pelo grupo](#requisitos-levantados-pelo-grupo)
- [Arquitetura](#arquitetura)
  - [Contexto](#contexto)
  - [Containers](#containers)
  - [Componentes de cada serviço](#componentes-de-cada-serviço)
  - [Clean Architecture](#clean-architecture)
  - [No Kubernetes](#no-kubernetes)
  - [Organização do repositório](#organização-do-repositório)
- [Banco de dados](#banco-de-dados)
  - [Justificativa do banco de dados](#justificativa-do-banco-de-dados)
  - [Modelo de dados](#modelo-de-dados)
  - [Scripts de criação](#scripts-de-criação)
- [Autenticação e segurança](#autenticação-e-segurança)
- [API](#api)
  - [Rotas](#rotas)
  - [Convenções](#convenções)
  - [Exemplo de uso](#exemplo-de-uso)
  - [Contratos em OpenAPI](#contratos-em-openapi)
- [Observabilidade](#observabilidade)
  - [Métricas](#métricas)
  - [Rastreamento](#rastreamento)
  - [Logs](#logs)
  - [Saúde](#saúde)
- [Como executar](#como-executar)
  - [Pré-requisitos](#pré-requisitos)
  - [Ambiente local](#ambiente-local)
  - [Endereços e portas](#endereços-e-portas)
  - [Se algo der errado](#se-algo-der-errado)
  - [Kubernetes, com escala automática](#kubernetes-com-escala-automática)
- [Testes](#testes)
  - [Unitários](#unitários)
  - [Integração e ponta a ponta](#integração-e-ponta-a-ponta)
  - [Processador e página, em container](#processador-e-página-em-container)
  - [Infraestrutura](#infraestrutura)
  - [Teste de carga](#teste-de-carga)
- [Scripts disponíveis](#scripts-disponíveis)
- [Variáveis de ambiente](#variáveis-de-ambiente)
  - [Limites e valores padrão](#limites-e-valores-padrão)
  - [Atualizar ou recriar o `.env`](#atualizar-ou-recriar-o-env)
  - [E-mail por um servidor SMTP real](#e-mail-por-um-servidor-smtp-real)
- [Decisões de arquitetura](#decisões-de-arquitetura)
- [Como contribuir](#como-contribuir)

## A solução

O enunciado pede que o protótipo aprovado pelos investidores vire um sistema com boas práticas de arquitetura: processar vários vídeos ao mesmo tempo, não perder pedidos em picos, exigir usuário e senha, mostrar o status e avisar em caso de erro. A solução atende a cada ponto assim:

| Requisito | Como foi atendido |
|---|---|
| Enviar um vídeo e baixar as imagens num `.zip` (RF01 a RF03) | Página com envio de vários arquivos, progresso, status e download |
| Processar mais de um vídeo ao mesmo tempo (RF04) | Dois processadores no Docker Compose; no Kubernetes, de 1 a 3, conforme a fila ([Escala automática](#escala-automática)) |
| Não perder requisições em picos (RF05) | Fila durável, outbox e confirmação em cada passo ([Garantias](#garantias)), com um [teste de carga](#teste-de-carga) de 200 vídeos que derruba serviços no meio |
| Proteção por usuário e senha (RF06) | Cadastro e login próprios, com token exigido em toda rota de vídeos ([Autenticação e segurança](#autenticação-e-segurança)) |
| Listagem de status dos vídeos (RF07) | Página "Meus vídeos", que se atualiza sozinha. Cada usuário só vê os seus |
| Notificação em caso de erro (RF08) | E-mail com o motivo. Também há aviso quando o vídeo fica pronto |
| Persistir os dados (RT01) | PostgreSQL para os registros, SeaweedFS para os arquivos e RabbitMQ para as mensagens, todos com volumes |
| Arquitetura escalável (RT02) | Serviços sem estado, com réplicas no Kubernetes |
| Versionamento no GitHub (RT03) | Este repositório, com `main` e `develop` protegidas e mudanças só por Pull Request |
| Testes que garantam a qualidade (RT04) | 765 testes automatizados, mais os de infraestrutura, carga e escala ([Qualidade](#qualidade-testes-cobertura-e-sonarqube)) |
| CI/CD (RT05) | GitHub Actions testa cada PR e publica as imagens a cada merge na `main` ([CI/CD](#cicd)) |
| Conceitos do curso (RC01 a RC05, p. 2) | [Desenho de arquitetura](#arquitetura); quatro microsserviços; [qualidade](#qualidade-testes-cobertura-e-sonarqube) com Clean Architecture, lint, testes e Sonar; mensageria no RabbitMQ; e ainda API Gateway, outbox, idempotência, máquina de estados e rastreamento |
| Stack recomendada (p. 3 e 4) | Docker, Kubernetes, RabbitMQ, PostgreSQL, Redis, Prometheus, Grafana e GitHub Actions |
| **Entregável:** documentação da arquitetura | Este README, os [contratos](docs/contratos.md) e as [decisões](#decisões-de-arquitetura) |
| **Entregável:** script de criação do banco e dos outros recursos | [Scripts de criação](#scripts-de-criação) |
| **Entregável:** link do GitHub | https://github.com/mauriciogmathias/fiapx-processador-videos |
| **Entregável:** vídeo de até 10 minutos | Entregue à parte |

Os códigos RF, RT e RC são os requisitos do enunciado, e os RL, os [levantados pelo grupo](#requisitos-levantados-pelo-grupo). Eles aparecem nos testes, nos commits e nas decisões.

### Microsserviços

| Serviço | Papel | Dados próprios | Consome | Publica |
|---|---|---|---|---|
| [**Autenticação**](backend/servicos/autenticacao) | Contas, login, emissão do token e senha nova | PostgreSQL, schema `autenticacao` | — | `senha-nova.solicitada` |
| [**Vídeos**](backend/servicos/videos) | Dono do ciclo do vídeo: recebe o arquivo, guarda o status, entrega o `.zip` e apaga o que venceu | PostgreSQL, schema `videos`; cache no Redis; arquivos no SeaweedFS | `video.processando`, `video.processado`, `video.falhou` e mensagens mortas | `video.enviado`, `notificacao.solicitada` |
| [**Processador**](backend/servicos/processador) | Confere o vídeo, extrai as imagens com o ffmpeg e gera o `.zip` | Nenhum banco; lê e grava arquivos no SeaweedFS | `video.enviado` | `video.processando`, `video.processado`, `video.falhou` |
| [**Notificação**](backend/servicos/notificacao) | Envia os e-mails: vídeo pronto, erro no vídeo e link de senha nova | PostgreSQL, schema `notificacao` | `notificacao.solicitada`, `senha-nova.solicitada` | — |

Os quatro ficam neste repositório, cada um com o próprio módulo Go, imagem e testes. O formato das mensagens e as regras das filas estão em [`docs/contratos.md`](docs/contratos.md).

### Diagrama geral

```mermaid
flowchart LR
    usuario(["Usuário"])
    nginx["<b>nginx</b><br/>página web e<br/>entrada única da API"]
    autenticacao["<b>Autenticação</b><br/>cadastro, login<br/>e senha nova"]
    videos["<b>Vídeos</b><br/>envio, status<br/>e download"]
    rabbitmq{{"<b>RabbitMQ</b><br/>filas quorum"}}
    processador["<b>Processador</b><br/>ffmpeg, de 1 a 3 réplicas"]
    notificacao["<b>Notificação</b><br/>e-mails"]
    keda["<b>KEDA</b><br/>escala automática"]
    email["Servidor SMTP<br/>Mailpit no ambiente local"]
    bancoAutenticacao[("PostgreSQL<br/>schema autenticacao")]
    bancoVideos[("PostgreSQL<br/>schema videos")]
    redis[("Redis<br/>cache da lista")]
    seaweedfs[("SeaweedFS<br/>vídeos e zips")]
    bancoNotificacao[("PostgreSQL<br/>schema notificacao")]

    usuario --> nginx
    nginx --> autenticacao
    nginx --> videos
    autenticacao --- bancoAutenticacao
    autenticacao -->|"link de senha nova"| rabbitmq
    videos <-->|"eventos"| rabbitmq
    videos --- bancoVideos
    videos --- redis
    videos --- seaweedfs
    rabbitmq <-->|"vídeo e resultado"| processador
    rabbitmq -->|"pedido de aviso"| notificacao
    keda -.->|"ajusta as réplicas pela fila"| processador
    notificacao --> email
    notificacao --- bancoNotificacao
    seaweedfs --- processador

    classDef servico fill:#fce4ec,stroke:#c2185b,color:#000
    classDef dado fill:#e3f2fd,stroke:#1565c0,color:#000
    classDef apoio fill:#f5f5f5,stroke:#616161,color:#000
    class autenticacao,videos,processador,notificacao servico
    class bancoAutenticacao,bancoVideos,bancoNotificacao,redis,seaweedfs,rabbitmq dado
    class nginx,keda,email apoio
```

Em rosa, os quatro microsserviços; em azul, onde ficam os dados. O PostgreSQL é um só, com um schema e um usuário para cada serviço. Os quatro também entregam métricas ao Prometheus e enviam rastros ao Jaeger, fora do desenho para ele continuar legível. O KEDA só existe no Kubernetes.

Nenhum serviço acessa o banco de outro: o que um precisa saber do outro chega por evento.

### Por que esta divisão

Cada serviço muda, falha e escala por um motivo diferente:

- **Autenticação:** é o único que conhece senhas e a chave que assina os tokens. O serviço de vídeos valida o token só com a chave pública.
- **Vídeos:** concentra o que o usuário vê, que é o envio, o status e o download. O status fica num lugar só, sem dois serviços disputando a mesma informação.
- **Processador:** faz o trabalho pesado. Isolado, pode ocupar a CPU ou cair sem afetar quem está enviando ou consultando. Sem banco nem dados do usuário, ganha réplicas à vontade.
- **Notificação:** depende de um servidor de e-mail externo. Se ele sair do ar, os avisos esperam na fila, com novas tentativas por cerca de 27 minutos, e nada mais para.

Os serviços conversam por eventos, e não por HTTP, porque numa chamada direta quem chama para quando o outro para. Com a fila, um serviço fora do ar atrasa o trabalho, mas não o perde ([ADR-003](docs/adr/ADR-003-padrao-de-comunicacao.md)).

### O que mudou em relação ao protótipo

| No protótipo | Problema | Agora |
|---|---|---|
| O vídeo é processado dentro da requisição HTTP | Se o servidor cai, o pedido se perde. Um pico dispara ffmpeg sem limite | O envio responde na hora, e o processamento sai de uma fila durável |
| Pastas nomeadas pelo horário, em segundos | Dois envios no mesmo segundo misturam as imagens de usuários diferentes | Cada vídeo tem um identificador único (UUID v7) |
| Arquivos no disco do servidor | Não dá para rodar uma segunda instância | Armazenamento de objetos, acessível a todas as réplicas |
| Sem login, com os arquivos públicos | Qualquer pessoa vê e baixa tudo | Login, e cada usuário só alcança os próprios vídeos |
| A lista mostra só os prontos, de todo mundo | O usuário não sabe se o vídeo dele falhou | Status de cada vídeo e aviso por e-mail |
| Sem banco, testes ou pipeline | — | PostgreSQL, testes em todas as camadas e CI/CD |

A regra que os investidores aprovaram continua a mesma: receber um vídeo, extrair uma imagem por segundo e entregar um `.zip`.

### Tecnologias

| Escolha | Por quê |
|---|---|
| **Go 1.27**, quase só com a biblioteca padrão | A linguagem do protótipo. Gera imagens pequenas, e a biblioteca padrão já traz HTTP, zip, criptografia e execução do ffmpeg |
| **HTML, CSS e JavaScript puros** | A interface tem poucas telas. Sem framework, não há etapa de build nem dependências para manter |
| **RabbitMQ 4.4**, com filas quorum e AMQP 1.0 | Traz prontos o limite de entregas, a espera entre tentativas e as mensagens mortas. O Kafka, também citado no enunciado, é mais pesado de operar, e o limite de entregas dele só ficou estável em 2026 |
| **PostgreSQL 18** | Transações: o status e o evento são gravados juntos, ou nenhum dos dois ([justificativa](#justificativa-do-banco-de-dados)) |
| **Redis 8** | Cache da lista, a consulta mais frequente. Se cair, a lista vem do banco |
| **SeaweedFS** | Armazenamento de objetos compatível com S3, acessível a todas as réplicas. Entrou no lugar do MinIO, que foi descontinuado |
| **nginx** | Uma entrada só: entrega a página, encaminha a API e limita tamanho e tentativas |
| **Kubernetes (kind) e KEDA** | Escala pelo tamanho da fila, que mostra a demanda melhor que a CPU |
| **Prometheus, Grafana e Jaeger** | Métricas, painéis e o caminho de cada vídeo pelos serviços |
| **GitHub Actions, GHCR e SonarQube Cloud** | Testes, publicação das imagens e análise de qualidade a cada mudança |

As alternativas avaliadas em cada escolha estão nas [decisões de arquitetura](#decisões-de-arquitetura).

### Caminho feliz

```mermaid
sequenceDiagram
    actor U as Usuário
    participant V as Vídeos
    participant R as RabbitMQ
    participant P as Processador
    participant N as Notificação

    U->>V: envia o vídeo
    Note over V: grava o arquivo, o registro<br/>e o evento
    V-->>U: 202, status RECEBIDO
    V-)R: video.enviado
    R-)P: entrega a uma réplica livre
    P-)R: video.processando
    R-)V: status PROCESSANDO
    Note over P: ffprobe confere, ffmpeg extrai<br/>1 imagem por segundo e gera o zip
    P-)R: video.processado
    R-)V: status CONCLUIDO
    V-)R: notificacao.solicitada
    R-)N: pedido de aviso
    N-->>U: e-mail "As imagens do seu vídeo estão prontas"
    U->>V: baixa o zip por um link temporário
```

O envio responde assim que o vídeo está gravado, sem esperar o processamento. O que acontece quando algo dá errado está logo abaixo.

### Outros fluxos

**Envio, com o evento garantido.** O vídeo só é aceito depois de gravado. A partir daí, o pedido sobrevive à queda de qualquer serviço:

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuário
    participant P as Página web
    participant N as nginx
    participant V as Serviço de Vídeos
    participant S as Armazenamento S3
    participant B as PostgreSQL
    participant R as RabbitMQ

    U->>P: seleciona um ou mais vídeos
    loop para cada vídeo, mostrando o progresso do envio
        P->>N: envia o vídeo com o token e o código do envio
        N->>V: repassa em streaming, sem gravar em disco
        V->>V: valida o token, a extensão, o tamanho e a assinatura do arquivo
        alt token inválido ou expirado
            V-->>P: erro de autenticação
        else arquivo recusado
            V-->>P: erro com a mensagem na tela
        else serviço saturado
            V-->>P: 503 com Retry-After
            Note over P: a página reenvia depois do tempo indicado
        else aceito
            V->>S: grava o vídeo em streaming
            V->>B: numa transação, grava o vídeo em RECEBIDO e o evento video.enviado na outbox
            V-->>P: 202 Accepted com o identificador do vídeo
        end
    end

    loop publicador da outbox, em segundo plano
        V->>B: busca eventos pendentes, sem disputa entre réplicas
        V->>R: publica video.enviado como mensagem persistente
        R-->>V: confirmação de publicação
        V->>B: marca o evento como publicado
    end
```

**Falha e aviso de erro.** Uma falha permanente vai direto para `ERRO`. Uma temporária, ou a queda do processador, é tentada de novo antes disso:

```mermaid
sequenceDiagram
    autonumber
    participant R as RabbitMQ
    participant PR as Processador
    participant V as Serviço de Vídeos
    participant B as PostgreSQL
    participant NT as Serviço de Notificação
    participant M as Servidor SMTP
    actor U as Usuário

    alt falha permanente
        PR->>R: publica video.falhou com o código do motivo
        PR->>R: confirma a mensagem (accept), porque o motivo já está na fila
        R->>V: entrega video.falhou
    else falha temporária ou queda do processador
        PR->>R: devolve a mensagem marcando falha, ou cai sem confirmar
        Note over R: a falha conta para o limite e a reentrega espera 30 s, 60 s e 90 s
        Note over R: passado o limite de entregas, a mensagem vai para as mensagens mortas
        R->>V: entrega a mensagem morta
    end

    V->>B: numa transação, muda para ERRO e grava o pedido de notificação na outbox
    V->>R: publicador da outbox envia o pedido, com confirmação
    R->>NT: entrega o pedido de notificação
    NT->>B: abre a transação e registra o vídeo como notificado
    alt o vídeo ainda não estava registrado
        NT->>M: envia o e-mail com a mensagem amigável
        NT->>B: confirma a transação
    end
    NT->>R: confirma a mensagem (accept)
    M-->>U: e-mail de erro
```

O e-mail traz uma mensagem do sistema, nunca a saída do ffmpeg. O aviso de vídeo pronto segue o mesmo caminho, a partir de `CONCLUIDO`.

**Acompanhamento e download.** A página só consulta enquanto há vídeo em andamento, e o zip sai por um link temporário:

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuário
    participant P as Página web
    participant N as nginx
    participant V as Serviço de Vídeos
    participant C as Redis
    participant B as PostgreSQL
    participant S as Armazenamento S3

    loop a cada 5 s, com vídeo em andamento e a aba visível, ou com um envio pendente
        P->>N: pede a lista de vídeos com o token
        N->>V: repassa
        V->>C: busca a listagem do usuário
        alt não está no cache
            V->>B: consulta os vídeos do usuário
            V->>C: guarda a listagem
        end
        V-->>P: lista com o status de cada vídeo
    end

    U->>P: clica em baixar um vídeo CONCLUIDO
    P->>N: pede o link de download com o token
    N->>V: repassa
    V->>B: o vídeo é do usuário, está CONCLUIDO e o zip não expirou?
    alt sim
        V-->>P: URL com token de download, válida por poucos minutos e só para este vídeo
        P->>N: o navegador abre a URL
        N->>V: repassa
        V->>V: valida o token de download
        V->>S: lê o zip
        V-->>P: transmite o zip em streaming
    else zip expirado
        V-->>P: 410 Gone com mensagem clara
    else vídeo de outro usuário ou inexistente
        V-->>P: não encontrado, sem revelar se o vídeo existe
    end
```

**Limpeza periódica.** De hora em hora, uma réplica do serviço de vídeos por vez apaga os arquivos vencidos, os que ficaram sem registro no banco e os vídeos originais que não puderam ser apagados na conclusão ([ADR-005](docs/adr/ADR-005-download-e-retencao-dos-arquivos.md)).

### Ciclo do vídeo

```mermaid
stateDiagram-v2
    [*] --> RECEBIDO: envio aceito (publica video.enviado)
    RECEBIDO --> PROCESSANDO: video.processando
    PROCESSANDO --> CONCLUIDO: video.processado
    PROCESSANDO --> ERRO: video.falhou ou tentativas esgotadas
    RECEBIDO --> CONCLUIDO: resultado antes do aviso
    RECEBIDO --> ERRO: falha antes do aviso
    CONCLUIDO --> [*]
    ERRO --> [*]
```

O que o serviço de vídeos faz ao receber cada evento ([`atualizar_status_video.go`](backend/servicos/videos/internal/casosdeuso/atualizar_status_video.go)):

| Status do vídeo | Evento | O serviço faz | Novo status |
|---|---|---|---|
| — | Envio pela página | Grava o arquivo; registra o vídeo e o `video.enviado` na mesma transação | `RECEBIDO` |
| `RECEBIDO` | `video.processando` | — | `PROCESSANDO` |
| `RECEBIDO` ou `PROCESSANDO` | `video.processado` | Guarda o endereço do `.zip`, pede o e-mail de vídeo pronto e apaga o vídeo original | `CONCLUIDO` |
| `RECEBIDO` ou `PROCESSANDO` | `video.falhou` (arquivo ilegível, formato não permitido ou longo demais) | Guarda o motivo e pede o e-mail de erro | `ERRO` |
| `RECEBIDO` ou `PROCESSANDO` | `video.enviado` nas mensagens mortas, depois de esgotar as tentativas ou sem o vídeo original | Guarda o motivo e pede o e-mail de erro | `ERRO` |
| `PROCESSANDO` | `video.processando`, de uma nova tentativa | Descarta | O mesmo |
| `CONCLUIDO` ou `ERRO` | Qualquer evento, repetido ou atrasado | Descarta | O mesmo |
| `CONCLUIDO` ou `ERRO` | 7 dias depois | Apaga os arquivos. O download de um `CONCLUIDO` passa a responder `410` | O mesmo |

O status só anda para a frente ([`video.go`](backend/servicos/videos/internal/dominio/video.go)). Se o resultado chegar antes do aviso de `PROCESSANDO`, o vídeo pula essa etapa, para nunca ficar preso.

### Garantias

Entre "vídeo aceito" e "zip pronto", há vários pontos em que um pedido poderia sumir. Cada um tem a sua proteção:

| Se… | O que acontece |
|---|---|
| a conexão do usuário cair no meio do envio | A página recomeça sozinha, até 3 vezes. Cada envio tem um código único, então repetir nunca cria um segundo vídeo |
| o serviço cair entre gravar no banco e publicar o evento | O evento é gravado na mesma transação do vídeo (**outbox**) e publicado quando o serviço volta |
| o RabbitMQ reiniciar | As filas *quorum* gravam as mensagens em disco, e só conta como publicada a mensagem que ele confirmou |
| o processador cair no meio de um vídeo | A mensagem só é confirmada no fim. Sem confirmação, ela volta para a fila |
| a falha for temporária | São até 4 tentativas, com esperas de 30, 60 e 90 segundos |
| todas as tentativas falharem | A mensagem vai para a fila de mensagens mortas, o vídeo vira `ERRO` e o usuário é avisado |
| a mesma mensagem chegar duas vezes | Todo consumidor é **idempotente**: um evento repetido não muda o resultado nem gera outro aviso. A única exceção é uma queda bem no meio do envio do e-mail |
| chegarem envios demais | O serviço de vídeos recebe 4 por vez e responde `503` com `Retry-After` aos outros, que a página repete sozinha |

A prova está no [teste de carga](#teste-de-carga): 200 vídeos, 50 enviados ao mesmo tempo, com o serviço de vídeos, o RabbitMQ e o processador derrubados no meio. Todos terminam em `CONCLUIDO`, com um único e-mail cada.

### Escala automática

No Docker Compose, sobem dois processadores, e o número muda com `--scale`. No Kubernetes, ele muda sozinho: o **KEDA** lê o tamanho da fila e mantém uma réplica do processador por vídeo, de 1 a 3. Medido com 6 vídeos de 3 minutos enviados juntos, pelo `infra/testes/verificar_escala.sh`:

| | Mac (arm64) | CI (Linux x64) |
|---|---|---|
| Chegou a 3 réplicas | 14 s | 21 s |
| Concluiu os 6 vídeos | 30 s | 68 s |
| Voltou a 1 réplica | 87 s | 125 s |

Reduzir não interrompe nenhum vídeo: a réplica que está no meio de um tem até 10 minutos para terminar. O CI repete essa prova, num cluster criado do zero, a cada mudança no código.

### Qualidade: testes, cobertura e SonarQube

| Módulo | Testes | Cobertura |
|---|---|---|
| Autenticação | 131 | 78,8% |
| Vídeos | 291 | 86,5% |
| Processador | 91 | 81,1% |
| Notificação | 60 | 78,8% |
| Compartilhado | 122 | 75,5% |
| Página web (regras e comunicação com a API) | 70 | 98,8% |

São testes unitários, de integração, com PostgreSQL, RabbitMQ, Redis e SeaweedFS de verdade, e ponta a ponta, com todos os serviços no ar. A cobertura foi medida em 30/12/2026, com os unitários e os de integração, e o CI mostra a atual no resumo de [cada execução](https://github.com/mauriciogmathias/fiapx-processador-videos/actions/workflows/go.yaml). Por pacote do back-end, está neste [relatório](docs/cobertura.png).

**SonarQube Cloud.** Cada PR passa pela análise, com o [resultado público](https://sonarcloud.io/summary/overall?id=mauriciogmathias_fiapx-processador-videos&branch=main). O código também segue o `gofmt`, o `go vet` e o `golangci-lint`.

**Além dos testes de código,** três scripts conferem o sistema de pé: a infraestrutura, a escala e a carga ([Scripts disponíveis](#scripts-disponíveis)). Os dois primeiros rodam no CI. O de carga não, porque derruba containers de propósito.

### CI/CD

```mermaid
flowchart LR
    pr["Pull Request"] --> verificacoes
    merge["Merge na main"] --> verificacoes

    subgraph verificacoes ["Verificações"]
        direction TB
        go["Go: lint, testes<br/>e cobertura"]
        ponta["Ponta a ponta<br/>no compose"]
        pagina["Testes<br/>da página"]
        infra["Infraestrutura<br/>do compose"]
        cluster["Cluster do zero<br/>e escala"]
    end

    verificacoes -->|"só na main,<br/>se tudo passar"| imagens["Imagens no GHCR<br/>Linux x64 e arm64"]
```

Os workflows ficam em [`.github/workflows/`](.github/workflows). Cada PR roda as verificações das partes que ele muda, e o Sonar. Na `main` rodam todas, e só então as imagens são publicadas:

- `ghcr.io/mauriciogmathias/fiapx-autenticacao`
- `ghcr.io/mauriciogmathias/fiapx-videos`
- `ghcr.io/mauriciogmathias/fiapx-processador`
- `ghcr.io/mauriciogmathias/fiapx-notificacao`
- `ghcr.io/mauriciogmathias/fiapx-pagina` (nginx com a página)

A tag `latest` é a última versão da `main`, e a `sha-<commit>` aponta sempre para o mesmo commit. Não repita uma publicação antiga pelo GitHub Actions: a `latest` voltaria para aquele commit.

O sistema roda localmente, sem nuvem: custa zero, e qualquer pessoa o reproduz por inteiro.

### Requisitos levantados pelo grupo

O enunciado apresenta a própria lista como "alguns dos pré-requisitos esperados", para ajudar na etapa de levantamento (p. 3). Estes são os que o grupo acrescentou, cada um a partir de um ponto do enunciado:

| ID | Requisito | Nasce de |
|---|---|---|
| RL01 | O usuário se cadastra na própria página, com nome de usuário, e-mail e senha, e já entra autenticado | RF06, RF08 |
| RL02 | O login usa nome de usuário e senha | RF06 |
| RL03 | Cada usuário só vê e só baixa os próprios vídeos | RF06, RF07 |
| RL04 | O usuário envia vários vídeos de uma vez, e cada um é processado de forma independente | RF04 |
| RL05 | O envio responde na hora, sem esperar o processamento | RF04, RF05 |
| RL06 | Cada vídeo tem um status visível: `RECEBIDO`, `PROCESSANDO`, `CONCLUIDO` ou `ERRO` | RF07 |
| RL07 | 1 imagem por segundo, em PNG, para `.mp4`, `.avi`, `.mov`, `.mkv`, `.wmv`, `.flv` e `.webm`, como no projeto base | RF02 |
| RL08 | Arquivo acima de 500 MB, de outro formato ou que não é vídeo é recusado no envio, com o motivo na tela | RF01, RF08 |
| RL09 | Uma falha temporária é tentada de novo antes de o vídeo ir para `ERRO` | RF05, RF08 |
| RL10 | O aviso de erro vai para o e-mail do cadastro | RF08 |
| RL11 | O número de processadores acompanha a demanda, sem intervenção | RF04, RT02 |
| RL12 | Métricas em painéis: vídeos por status, tempo de processamento, filas e erros | Stack recomendada (p. 3) |
| RL13 | O CI mostra a cobertura de testes de cada serviço | RT04, RT05 |
| RL14 | Vídeo com mais de 10 minutos termina em `ERRO`, com o motivo. O limite de tamanho sozinho não basta: um vídeo leve e longo geraria milhares de imagens | RF04, RF05, RT02 |
| RL15 | O vídeo original é apagado quando o processamento conclui. O zip e o vídeo com erro ficam 7 dias | RF03, RT01 |
| RL16 | O status nunca volta atrás, e a mensagem de erro é um texto do sistema, nunca a saída do ffmpeg | RF07, RF08 |
| RL17 | A página mostra o progresso de cada envio | RF01 |
| RL18 | Limite de tentativas de login e de senha nova por endereço IP | RF06 |
| RL19 | O usuário também recebe um e-mail quando o vídeo fica pronto | RF07, RF08 |
| RL20 | Quem esqueceu a senha cria outra por um link enviado ao e-mail, que vale 30 minutos e uma única vez | RF06 |
| RL21 | O caminho de cada vídeo pelos serviços aparece numa linha do tempo única | Stack recomendada (p. 3) |

## Arquitetura

Os níveis abaixo seguem o modelo C4. O [Diagrama geral](#diagrama-geral) já mostra os containers e as ligações entre eles.

### Contexto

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

### Containers

| Container | Responsabilidade | Tecnologia | Réplicas |
|---|---|---|---|
| Página web | Cadastro, login, envio com progresso, lista de status e download | HTML, CSS e JavaScript puros, servidos pelo nginx | — |
| nginx (API Gateway) | Ponto de entrada único: serve a página, encaminha as rotas e aplica limite de tamanho, tempos máximos, `Content-Security-Policy` e limite de tentativas de login e de senha nova | nginx, imagem oficial | 1 |
| Serviço de Autenticação | Contas, login, token e senha nova | Go, PBKDF2, Ed25519 | 1 no compose; 2 no Kubernetes |
| Serviço de Vídeos | Envio, status, download e limpeza dos arquivos | Go, `database/sql`, API S3 | 1 no compose; 2 no Kubernetes |
| Processador | Confere o vídeo, extrai as imagens e gera o `.zip` | Go, ffmpeg e ffprobe | 2 no compose; de 1 a 3 no Kubernetes, com escala automática |
| Serviço de Notificação | Os três e-mails do sistema | Go, `net/smtp` | 1 |
| PostgreSQL | Usuários, vídeos, outbox e notificações enviadas, cada serviço no próprio schema e com o próprio usuário de banco | PostgreSQL | 1 |
| Redis | Cache da listagem de status | Redis | 1 |
| RabbitMQ | Filas duráveis entre os serviços, com espera antes de cada nova tentativa e fila de mensagens mortas | RabbitMQ 4.4, filas quorum, protocolo AMQP 1.0 | 1 |
| Armazenamento de objetos | Vídeos originais e zips, compartilhados entre as réplicas | SeaweedFS, acessado pela API S3 | 1 |
| Prometheus e Grafana | Coleta das métricas de cada serviço e painéis | Prometheus, Grafana | 1 |
| Jaeger | Recebe os rastros dos serviços e mostra a linha do tempo de cada vídeo | Jaeger, protocolo OTLP | 1 |
| KEDA | Lê o tamanho da fila e ajusta as réplicas do processador; só no Kubernetes | KEDA | 1 |

### Componentes de cada serviço

As relações tracejadas, **implementam**, são a inversão de dependência: o caso de uso define a interface, e o adaptador a implementa. Na autenticação, as interfaces dos repositórios ficam no domínio.

#### Serviço de Vídeos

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

#### Processador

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

#### Serviço de Autenticação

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

#### Serviço de Notificação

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

### Clean Architecture

Os quatro serviços têm a mesma estrutura:

```
backend/servicos/<servico>/
├── cmd/                   → monta as dependências e inicia o serviço
├── internal/
│   ├── dominio/           → regras de negócio em Go puro, sem HTTP, banco ou fila
│   ├── casosdeuso/        → um tipo por ação, como ReceberVideo e ProcessarVideo
│   ├── adaptadores/       → rotas HTTP, repositórios, filas, armazenamento e e-mail
│   └── infraestrutura/    → configuração e conexões
└── migracoes/             → tabelas do serviço, em SQL (menos no processador, que não tem banco)
```

**Princípios aplicados:**

- **Dependências para dentro:** o domínio não importa HTTP, banco, fila nem módulo externo. Por isso as regras são testadas sem nada no ar.
- **Um tipo por ação:** cada caso de uso faz uma coisa, como [`ReceberVideo`](backend/servicos/videos/internal/casosdeuso/receber_video.go) e [`ProcessarVideo`](backend/servicos/processador/internal/casosdeuso/processar_video.go).
- **Tecnologia atrás de interface:** trocar um banco, uma fila ou um armazenamento só mexe no adaptador dele.
- **Composição num lugar só:** `cmd/` monta as dependências e inicia o serviço.

Na página vale a mesma ideia: `regras/` não toca na tela nem na API, `tela/` desenha e `servico.js` conversa com o servidor.

### No Kubernetes

```mermaid
flowchart TB
    usuario(["Usuário<br/>localhost:8080"])

    subgraph cluster ["kind — namespace fiapx"]
        pagina["pagina (nginx)<br/>1 réplica · NodePort"]
        autenticacao["autenticacao<br/>2 réplicas"]
        videos["videos<br/>2 réplicas"]
        processador["processador<br/>1 a 3 réplicas"]
        notificacao["notificacao<br/>1 réplica"]
        dados[("postgres · rabbitmq · seaweedfs<br/>StatefulSets com volume")]
        redis[("redis")]
        mailpit["mailpit"]
        observabilidade["prometheus · grafana · jaeger"]
    end

    keda["KEDA<br/>namespace keda"]

    usuario --> pagina
    pagina --> autenticacao
    pagina --> videos
    autenticacao --> dados
    videos --> dados
    videos --> redis
    processador --> dados
    notificacao --> dados
    keda -.->|"lê o tamanho da fila"| dados
    keda -.->|"ajusta as réplicas"| processador
    notificacao -->|"e-mails"| mailpit
```

Os manifestos ficam em [`infra/kubernetes/`](infra/kubernetes), montados com o Kustomize a partir dos mesmos arquivos de configuração do Docker Compose. Fora do desenho, para ele continuar legível: os quatro serviços entregam métricas ao Prometheus e enviam rastros ao Jaeger, e as senhas chegam por um Secret criado a partir do `.env`.

Só a página é acessível de fora do cluster. Os containers dos serviços rodam sem root, com verificação de saúde e limites de recursos.

### Organização do repositório

| Pasta | Conteúdo |
|---|---|
| [`backend/`](backend) | Tudo o que é Go: os quatro serviços em `servicos/`, o módulo `compartilhado/` e a configuração do lint |
| [`frontend/`](frontend) | A página web (`pagina/`) e os testes dela (`testes/`) |
| [`infra/`](infra) | O que serve às duas partes: criação do banco, filas do RabbitMQ, nginx, monitoramento, manifestos do Kubernetes e scripts |
| [`docs/`](docs) | [Contratos](docs/contratos.md) entre os serviços e da API, decisões ([`rfc/`](docs/rfc) e [`adr/`](docs/adr)), relatório de cobertura e imagens |

## Banco de dados

### Justificativa do banco de dados

O **PostgreSQL** foi escolhido por:

- **Transações:** o registro do vídeo e o evento da outbox são gravados juntos, ou nenhum dos dois. É a base da garantia de não perder pedidos.
- **Concorrência entre réplicas:** `FOR UPDATE SKIP LOCKED` deixa várias réplicas publicarem eventos sem disputar as mesmas linhas, e o *advisory lock* garante que só uma aplique as migrações ou faça a limpeza por vez.
- **Integridade:** chaves únicas impedem dois usuários com o mesmo nome e dois vídeos com o mesmo código de envio, mesmo com pedidos simultâneos.
- **Isolamento num banco só:** cada serviço tem o seu schema e um usuário com permissão só nele. É o próprio banco que impede um serviço de ler as tabelas de outro. Um PostgreSQL por serviço isolaria mais, mas seriam três bancos para operar num ambiente local.

Os vídeos e os `.zip` não ficam no banco: vão para o SeaweedFS, e a tabela guarda só o endereço deles.

> **Justificativa completa, com as alternativas:** [RFC-003 — Escolha do banco e do armazenamento](docs/rfc/RFC-003-banco-e-armazenamento.md).

### Modelo de dados

```mermaid
erDiagram
    usuarios ||--o| recuperacoes_senha : "pede"
    usuarios ||..o{ videos : "envia (referência lógica)"
    videos ||..o{ outbox : "gera eventos"
    videos ||..o| notificacoes_enviadas : "gera um aviso"

    usuarios {
        uuid id PK "UUID v7"
        text nome_usuario UK
        text email UK "sem diferenciar maiusculas"
        text hash_senha "algoritmo, iteracoes, salt e hash"
        timestamptz criado_em
    }
    recuperacoes_senha {
        uuid id_usuario PK, FK
        text hash_codigo UK "SHA-256 do codigo do link"
        timestamptz criada_em
        timestamptz expira_em
    }
    videos {
        uuid id PK "UUID v7"
        uuid id_usuario "vem do token"
        uuid codigo_envio "unico por usuario, opcional"
        text nome_usuario "para o aviso"
        text email_usuario "para o aviso"
        text nome_arquivo "so para exibicao"
        bigint tamanho_bytes
        text chave_objeto_video
        text chave_objeto_zip "em CONCLUIDO"
        text status
        integer quantidade_frames "em CONCLUIDO"
        text codigo_motivo_erro "em ERRO"
        timestamptz recebido_em
        timestamptz atualizado_em
        timestamptz finalizado_em
        timestamptz video_original_apagado_em
        timestamptz arquivos_expirados_em
    }
    outbox {
        uuid id PK "igual ao idEvento"
        text chave_roteamento
        jsonb conteudo "a mensagem completa"
        timestamptz criado_em
        timestamptz publicado_em "vazio enquanto pendente"
        text contexto_rastro "opcional"
    }
    notificacoes_enviadas {
        uuid id_notificacao PK
        timestamptz enviada_em
    }
```

**Explicação dos relacionamentos:**

- **`usuarios` 1—0..1 `recuperacoes_senha`:** no máximo um pedido de senha nova em aberto por conta. Pedir de novo substitui o anterior, e só o hash do código é gravado.
- **`usuarios` 1—N `videos`:** referência lógica, sem chave estrangeira, porque cada tabela está no schema de um serviço. O identificador do usuário vem do token.
- **`videos` 1—N `outbox`:** os eventos que o vídeo gerou. Os publicados são apagados pela limpeza periódica.
- **`videos` 1—0..1 `notificacoes_enviadas`:** a chave é o identificador do vídeo ou do pedido de senha nova, o que impede dois avisos iguais.

Linhas tracejadas são ligações sem chave estrangeira. Os índices, as regras de cada coluna, o cache e a organização dos arquivos estão nos [contratos](docs/contratos.md#8-o-que-cada-serviço-guarda).

### Scripts de criação

Ninguém roda script à mão: tudo é criado quando o ambiente sobe.

| Recurso | Script |
|---|---|
| Schemas e usuários do PostgreSQL | [`infra/banco_de_dados/criar_schemas_e_usuarios.sh`](infra/banco_de_dados/criar_schemas_e_usuarios.sh) |
| Tabelas de autenticação | [`backend/servicos/autenticacao/migracoes/`](backend/servicos/autenticacao/migracoes) |
| Tabelas de vídeos e outbox | [`backend/servicos/videos/migracoes/`](backend/servicos/videos/migracoes) |
| Tabela de notificações | [`backend/servicos/notificacao/migracoes/`](backend/servicos/notificacao/migracoes) |
| Exchanges, filas e regras do RabbitMQ | [`infra/mensageria/definicoes.json`](infra/mensageria/definicoes.json) |
| Bucket dos vídeos e zips | [`compose.yaml`](compose.yaml), no serviço `seaweedfs` |
| Painel do Grafana | [`infra/monitoramento/grafana/`](infra/monitoramento/grafana) |

## Autenticação e segurança

```mermaid
sequenceDiagram
    actor U as Usuário
    participant N as nginx
    participant A as Autenticação
    participant V as Vídeos

    U->>N: login com nome de usuário e senha
    N->>N: limita as tentativas por IP
    N->>A: encaminha
    A->>A: recalcula o hash e compara em tempo constante
    alt nome ou senha incorretos
        A-->>U: 401, com a mesma mensagem nos dois casos
    else corretos
        A-->>U: token assinado com a chave privada, 60 minutos
    end
    U->>N: GET /api/videos com o token
    N->>V: encaminha
    V->>V: confere a assinatura com a chave pública, a validade e o destino
    alt token ausente, inválido ou vencido
        V-->>U: 401
    else válido
        V-->>U: só os vídeos do dono do token
    end
```

O serviço de vídeos valida o token sozinho, sem consultar a autenticação. O token é um JWT com `alg` igual a `Ed25519`, e qualquer outro algoritmo é recusado:

| Campo | Conteúdo |
|---|---|
| `iss` e `aud` | `fiapx-autenticacao` e `fiapx` |
| `sub` | Identificador do usuário |
| `nomeUsuario` e `email` | Usados na página e nos avisos por e-mail |
| `iat` e `exp` | Emissão e expiração, 60 minutos depois |

- **Senhas:** PBKDF2-HMAC-SHA256, com 600 mil iterações e um salt por usuário. Vem na biblioteca padrão do Go; o bcrypt não, e limita a senha a 72 bytes.
- **Senha nova:** por um link no e-mail, que vale 30 minutos e uma única vez. A resposta é a mesma se a conta não existir.
- **Propriedade:** o usuário vem sempre do token. O vídeo de outra pessoa responde `404`, sem revelar que existe.
- **Limite de tentativas:** 10 por minuto por endereço IP, com folga de 20 seguidas, no login e na senha nova.
- **Arquivos:** conferidos pelo conteúdo, não só pela extensão. O nome enviado nunca vira caminho no servidor, e o ffmpeg roda sem shell, com tempo máximo.
- **Download:** link temporário assinado (HMAC), que vale 5 minutos e serve só para aquele vídeo. O armazenamento nunca fica exposto.
- **Segredos:** nenhum no repositório. Um script gera senhas e chaves aleatórias em cada máquina.

**Senha nova por e-mail:**

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuário
    participant P as Página web
    participant A as Serviço de Autenticação
    participant B as PostgreSQL
    participant Q as RabbitMQ
    participant T as Serviço de Notificação

    U->>P: informa o e-mail em "Esqueci minha senha"
    P->>A: pede o link (pelo nginx)
    A->>B: busca o usuário pelo e-mail
    alt existe conta
        A->>B: grava o hash do código, no lugar do pedido anterior
        A->>Q: publica senha-nova.solicitada e espera a confirmação
        Q->>T: entrega o pedido
        T->>U: e-mail com o link, válido por 30 minutos
    end
    A-->>P: 202, igual com ou sem conta
    U->>P: abre o link e digita a senha nova
    P->>A: envia o código e a senha (pelo nginx)
    A->>B: apaga o pedido e troca a senha, num comando só
    A-->>P: senha trocada, ou link inválido
```

O porquê dessa estratégia está na [RFC-001](docs/rfc/RFC-001-estrategia-autenticacao.md). Os controles de segurança e as limitações aceitas, como o uso só de HTTP em `localhost`, estão no [ADR-006](docs/adr/ADR-006-controles-de-seguranca.md).

## API

Tudo passa por `http://localhost:8080`. As rotas com 🔒 exigem o cabeçalho `Authorization: Bearer <token>` e respondem `401` sem um token válido.

### Rotas

| Rota | O que faz | Sucesso | Erros |
|---|---|---|---|
| `POST /api/autenticacao/cadastro` | Cria a conta e já devolve o token | `201` | `400` campo inválido, `409` nome ou e-mail em uso |
| `POST /api/autenticacao/login` | Devolve o token | `200` | `400` corpo inválido, `401` nome ou senha incorretos, `429` muitas tentativas |
| `POST /api/autenticacao/recuperacao-senha` | Envia por e-mail o link de senha nova. A resposta é a mesma se a conta não existir | `202` | `400` e-mail inválido, `429` muitas tentativas, `503` envio indisponível, só quando a conta existe |
| `POST /api/autenticacao/nova-senha` | Troca a senha com o código do link | `204` | `400` senha ou link inválido, `429` muitas tentativas |
| 🔒 `POST /api/videos` | Recebe um vídeo, no campo `arquivo` | `202` | `400` sem arquivo ou com o `Codigo-Envio` inválido, `413` acima de 500 MB, `415` não é um vídeo aceito, `503` servidor cheio, com `Retry-After` |
| 🔒 `GET /api/videos` | Lista os vídeos do usuário, com o status | `200` | — |
| 🔒 `POST /api/videos/{idVideo}/link-download` | Gera o link temporário do `.zip` | `200` | `404` não existe ou é de outro usuário, `409` ainda não concluiu, `410` prazo encerrado |
| `GET /api/videos/{idVideo}/arquivo` | Baixa o `.zip`, com o token que vem no link | `200` | `403` link inválido ou vencido, `410` prazo encerrado |

O envio aceita ainda o cabeçalho `Codigo-Envio`, um UUID criado por quem envia: repetir um envio com o mesmo código nunca cria um segundo vídeo.

### Convenções

- **Formato:** JSON em UTF-8, com campos em camelCase e em português, sem acento (`nomeUsuario`, `recebidoEm`).
- **Identificadores:** UUID v7, em texto (`0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30`).
- **Datas:** RFC 3339 em UTC (`2026-12-14T18:30:00Z`).
- **Erros:** toda resposta de erro tem o mesmo corpo, com um código estável para a página decidir o que fazer e uma mensagem pronta para mostrar ao usuário:

  ```json
  { "codigo": "ARQUIVO_MUITO_GRANDE", "mensagem": "O vídeo excede o limite de 500 MB." }
  ```

- **Erros comuns a todos os serviços:** `NAO_ENCONTRADO` (404) para rota inexistente e `ERRO_INTERNO` (500) para falha inesperada, com mensagem genérica; a causa fica só no log.
- **Erros do nginx:** `ARQUIVO_MUITO_GRANDE` (413) e `MUITAS_TENTATIVAS` (429) usam o mesmo corpo. Com um serviço fora do ar, o nginx responde `502` ou `504` sem esse corpo, e a página avisa que está sem conexão.

### Exemplo de uso

Para testar pela linha de comando, rode isto com o [sistema no ar](#ambiente-local), dentro da pasta do projeto. Se repetir, troque o nome e o e-mail, porque a conta já existe:

```sh
token=$(curl --silent http://localhost:8080/api/autenticacao/cadastro \
  --header 'Content-Type: application/json' \
  --data '{"nomeUsuario":"maria","email":"maria@exemplo.com","senha":"uma frase longa"}' |
  python3 -c 'import json, sys; print(json.load(sys.stdin)["token"])')

curl --header "Authorization: Bearer $token" \
  --form 'arquivo=@backend/servicos/videos/testes/pontaaponta/testdata/video_um_minuto.mp4' \
  http://localhost:8080/api/videos

curl --header "Authorization: Bearer $token" http://localhost:8080/api/videos
```

### Contratos em OpenAPI

Os corpos, os campos e os exemplos estão em OpenAPI 3.1. O Swagger UI mostra cada contrato formatado, no navegador. Ele é um site público que só lê o arquivo, então o botão de testar não funciona por lá.

| Serviço | Ver formatado | Arquivo |
|---|---|---|
| Autenticação | [Abrir no Swagger UI](https://petstore.swagger.io/?url=https://raw.githubusercontent.com/mauriciogmathias/fiapx-processador-videos/main/docs/api-autenticacao.yaml) | [`api-autenticacao.yaml`](docs/api-autenticacao.yaml) |
| Vídeos | [Abrir no Swagger UI](https://petstore.swagger.io/?url=https://raw.githubusercontent.com/mauriciogmathias/fiapx-processador-videos/main/docs/api-videos.yaml) | [`api-videos.yaml`](docs/api-videos.yaml) |

## Observabilidade

### Métricas

O **Grafana** abre no painel do sistema: vídeos por status, tamanho das filas, tempo de processamento, réplicas, e-mails e respostas da API. Aqui, durante o [teste de carga](#teste-de-carga), com os dois picos de 200 vídeos. No segundo, os serviços caem no meio, e os gráficos mostram a falha e a recuperação:

![Painel do Grafana durante o teste de carga](docs/imagens/grafana.png)

Cada serviço entrega as suas métricas em `GET /metricas`, no formato de texto 0.0.4 do Prometheus, só na rede interna ([ADR-007](docs/adr/ADR-007-observabilidade.md)). O Prometheus coleta a cada 10 segundos, e o painel do Grafana (`infra/monitoramento/grafana/paineis/visao-geral.json`) usa estes nomes: mudar um deles exige mudar o painel no mesmo PR.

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

### Rastreamento

O **Jaeger** mostra o caminho de cada vídeo pelos serviços, do envio ao e-mail, com o tempo de cada etapa. O contexto do rastro (`traceparent`) viaja em cada mensagem e fica gravado na outbox, então a linha do tempo não se quebra na fila:

![Linha do tempo de um vídeo no Jaeger](docs/imagens/jaeger.png)

Para ler uma linha do tempo:

- Um trecho vermelho diz que aquela etapa não terminou, não de quem foi o erro. A causa está no log.
- Na primeira tentativa há sempre uma busca com `encontrado=false`: é o processador conferindo se o `.zip` já existe.
- Uma nova tentativa aparece na mesma linha do tempo, ao lado da anterior.

### Logs

Cada serviço escreve um JSON por linha na saída padrão:

```json
{"time":"2026-12-29T02:12:42.951707044Z","level":"INFO","msg":"video processado","servico":"processador",
 "idVideo":"01a2bf92-0373-7d42-b961-7a3aa119dffd","tentativa":1,"duracaoMs":14797,
 "idRastro":"2701f932c8994efc5976fa0e3338d8e6"}
```

O `idRastro` é o mesmo nos logs de todos os serviços por onde o vídeo passou. Cole-o em *Lookup by Trace ID*, no Jaeger, para ir do log à linha do tempo. Senhas e tokens nunca aparecem nos logs.

### Saúde

| Rota | Uso |
|---|---|
| `GET /saude` | Responde `503` sem as dependências: o banco ou, no processador, o RabbitMQ. Usada pelo Docker Compose e pelo Kubernetes |
| `GET /metricas` | Coletada pelo Prometheus a cada 10 segundos |

As duas só existem na rede interna; o nginx não as encaminha.

## Como executar

Esta parte não supõe nada sobre o projeto: siga na ordem, copiando os comandos.

### Pré-requisitos

São três programas para instalar. O sistema inteiro roda dentro de containers.

- **Git**
- **Docker**, com o Docker Compose 5.0 ou superior
- **Go** 1.27 ou superior, que gera as chaves do `.env` e roda os testes, inclusive o de carga

| Sistema | Como instalar |
|---|---|
| macOS | [Docker Desktop](https://docs.docker.com/desktop/setup/install/mac-install/) e [Go](https://go.dev/doc/install). O Git vem com `xcode-select --install` |
| Windows | [WSL 2](https://learn.microsoft.com/windows/wsl/install) com o Ubuntu e [Docker Desktop](https://docs.docker.com/desktop/setup/install/windows-install/), com a integração do WSL ligada. **Rode todos os comandos no terminal do Ubuntu**, porque os scripts são de shell. O Git e o Go também são instalados nele, como no Linux |
| Linux | [Docker Engine](https://docs.docker.com/engine/install/) com o plugin do Compose, e os [passos após a instalação](https://docs.docker.com/engine/install/linux-postinstall/), para usar o Docker sem `sudo`. O [Go](https://go.dev/doc/install), pelo site oficial, porque o `apt` costuma trazer uma versão antiga. E o Git |

Os scripts também usam `openssl`, `curl` e `python3`, que já vêm no macOS e no Ubuntu.

Reserve 8 GB de disco e 4 GB de memória para o Docker.

Confira se está tudo certo, com o Docker aberto. Cada comando precisa mostrar uma versão:

```sh
git --version
go version
docker compose version
docker version
```

### Ambiente local

**1. Baixe o projeto e entre na pasta**

```sh
git clone https://github.com/mauriciogmathias/fiapx-processador-videos.git
cd fiapx-processador-videos
```

**2. Crie o arquivo de configuração**

```sh
infra/criar_arquivo_env.sh
```

Deve aparecer `O .env foi criado com segredos aleatorios.` Esse arquivo guarda as senhas da sua máquina e nunca vai para o Git.

**3. Suba o sistema**

```sh
docker compose up --detach --wait --build
```

Na primeira vez, ele baixa e compila tudo, por isso demora mais que nas seguintes. O comando termina sozinho quando os 14 containers estão `Healthy`. O compose cuida do resto: cria os schemas, as tabelas, as filas e o bucket. Para conferir a qualquer momento: `docker compose ps`.

**4. Crie os vídeos de teste**

```sh
infra/criar_videos_teste.sh
```

O script cria a pasta `videos-fiapx` na sua pasta pessoal, com um vídeo de 1 minuto, um estragado, dois longos, de quase 10 minutos, e um arquivo que não é vídeo. Abra essa pasta numa janela:

| Sistema | Comando |
|---|---|
| macOS | `open ~/videos-fiapx` |
| Windows, no terminal do Ubuntu | `(cd ~/videos-fiapx && explorer.exe .)` |
| Linux | `xdg-open ~/videos-fiapx` |

**5. Use a página**

Abra **http://localhost:8080** no navegador e siga a tabela, arrastando os arquivos da pasta para a página:

| Faça | Deve acontecer |
|---|---|
| Clique em **Criar conta** e preencha. O e-mail pode ser inventado, como `ana@exemplo.com` | A tela "Meus vídeos" abre, já com a sua conta |
| Arraste o `aula.mp4` para a página | O status começa em **Recebido** e chega a **Concluído, 60 imagens**. A lista se atualiza a cada 5 segundos, então **Processando** pode nem aparecer |
| Clique em **Baixar zip** e abra o arquivo | 60 imagens PNG, de `frame_0001.png` a `frame_0060.png` |
| Arraste o `estragado.mp4` | Status **Erro**, com o motivo |
| Arraste o `documento.txt` | **Não enviado**, na hora |
| Arraste os dois vídeos `longo` de uma vez | Os dois ficam em **Processando** ao mesmo tempo e chegam a **Concluído, 590 imagens** |
| Abra **http://127.0.0.1:8025** | Os e-mails de vídeo pronto e de erro. Nenhum sai da sua máquina |
| Clique em **Sair** e depois em **Esqueci minha senha** | O link para criar outra senha chega na mesma caixa de e-mails |

**6. Veja o sistema por dentro**

| Abra | O que ver |
|---|---|
| http://127.0.0.1:3000 | O painel do **Grafana**, com vídeos, filas e tempos. Usuário `admin`; a senha é o que vem depois do `=` em `grep SENHA_GRAFANA .env` |
| http://127.0.0.1:16686 | O **Jaeger**. Em *Service*, escolha `videos` e clique em *Find Traces*: cada `POST /api/videos` é o caminho completo de um vídeo |
| http://127.0.0.1:15672 | O painel do **RabbitMQ**, com as filas na aba *Queues and Streams*. Usuário e senha são o que vem depois do `=` em `grep RABBITMQ .env` |

**7. Quando terminar**

Escolha conforme o que quiser. Para limpar tudo, use os dois últimos:

| Para | Comando |
|---|---|
| Parar e guardar tudo | `docker compose stop`. Para voltar: `docker compose start --wait` |
| Apagar tudo, inclusive contas e vídeos | `docker compose down --volumes` |
| Apagar os vídeos de teste da sua pasta | `rm -r ~/videos-fiapx` |

Para ver a escala automática, siga para [Kubernetes](#kubernetes-com-escala-automática). Para ver o sistema resistir a quedas, rode o [teste de carga](#teste-de-carga).

### Endereços e portas

| Componente | Endereço nesta máquina | Uso |
|---|---|---|
| Aplicação (nginx) | http://localhost:8080 | Página e API: a única entrada do sistema |
| Mailpit | http://127.0.0.1:8025 e `127.0.0.1:1025` (SMTP) | Caixa de entrada dos e-mails de teste |
| Grafana | http://127.0.0.1:3000 | Painel. Usuário `admin`, senha em `SENHA_GRAFANA` no `.env` |
| Prometheus | http://127.0.0.1:9090 | Consulta direta das métricas |
| Jaeger | http://127.0.0.1:16686 | Linha do tempo de cada vídeo. Busque por `idVideo=<identificador>` em *Attributes* |
| RabbitMQ | http://127.0.0.1:15672 e `127.0.0.1:5672` (AMQP) | Painel das filas. Usuário e senha no `.env` |
| PostgreSQL | `127.0.0.1:5432`, banco `fiapx` | Um schema e um usuário por serviço |
| Redis | `127.0.0.1:6379` | Cache da lista, com senha |
| SeaweedFS | http://127.0.0.1:8333 (API S3) | Bucket `fiapx-arquivos` |

Os quatro serviços não publicam porta: autenticação e vídeos são acessados pelo nginx, e o processador e a notificação só consomem filas.

Para mudar o número de processadores: `docker compose up --detach --scale processador=3`. Depois de mudar o código ou a página: `docker compose up --detach --wait --build`.

### Se algo der errado

| O que aparece | O que fazer |
|---|---|
| `Cannot connect to the Docker daemon` | Abra o Docker Desktop e espere ele iniciar |
| `permission denied` ao usar o Docker, no Linux | Faltam os [passos após a instalação](https://docs.docker.com/engine/install/linux-postinstall/). Depois deles, saia da sessão e entre de novo |
| `port is already allocated` ou `address already in use` | Outro programa usa uma das portas: 8080, 5432, 5672, 15672, 6379, 8333, 1025, 8025, 3000, 9090 ou 16686. Feche-o e suba de novo |
| `Instale o Go` ou `Instale o openssl` ao criar o `.env` | Falta o programa, ou o terminal foi aberto antes da instalação. Instale e abra outro terminal |
| `defina no .env` | Rode `infra/criar_arquivo_env.sh` e suba de novo |
| `bad interpreter` ou `^M`, no Windows | O projeto foi clonado fora do WSL. Clone de novo, pelo terminal do Ubuntu |
| Um container não fica `Healthy` | Veja o motivo com `docker compose logs <serviço>`, por exemplo `docker compose logs videos` |
| "Muitas tentativas seguidas" ao entrar | É o limite de segurança. Espere um pouco e tente de novo |
| Quer recomeçar do zero | `docker compose down --volumes`, apague o `.env` e volte ao passo 2 |

### Kubernetes, com escala automática

O mesmo sistema num cluster local, em que o número de processadores acompanha o tamanho da fila, de 1 a 3. Além do Docker, precisa do [kind](https://kind.sigs.k8s.io/) 0.32 ou superior, do [`kubectl`](https://kubernetes.io/docs/tasks/tools/) e de um Docker com pelo menos 4 CPUs (o ideal são 6) e 5 GB de memória.

Com o `.env` já criado, pare o compose, porque os dois usam a porta 8080. Os dados dele ficam guardados. Depois, suba o cluster. O script instala o KEDA, constrói as imagens e sobe tudo:

```sh
docker compose stop
infra/subir_kubernetes.sh
```

Para conferir a escala, este script envia 6 vídeos e espera o processador chegar a 3 réplicas e voltar a 1:

```sh
infra/testes/verificar_escala.sh
```

A página fica em http://localhost:8080. Só ela é acessível de fora do cluster; os outros componentes precisam de um redirecionamento, que dura enquanto o comando estiver rodando:

| Componente | Comando | Endereço |
|---|---|---|
| E-mails (Mailpit) | `kubectl --context kind-fiapx --namespace fiapx port-forward service/mailpit 8025` | http://127.0.0.1:8025 |
| Grafana | `kubectl --context kind-fiapx --namespace fiapx port-forward service/grafana 3000` | http://127.0.0.1:3000 |
| Jaeger | `kubectl --context kind-fiapx --namespace fiapx port-forward service/jaeger 16686` | http://127.0.0.1:16686 |

Para ver a escala acontecendo: `kubectl --context kind-fiapx --namespace fiapx get pods --selector app=processador --watch`.

Depois de mudar o código ou os manifestos, rode o `infra/subir_kubernetes.sh` de novo. Para apagar o cluster, com os dados dele: `kind delete cluster --name fiapx`. Para voltar ao compose depois disso: `docker compose start`.

- **Se alguma senha do `.env` mudar**, apague o cluster antes de rodar o script: os volumes guardam as senhas antigas, e os serviços não conseguiriam conectar.
- **No cluster, os e-mails ficam sempre no Mailpit**, com links para `http://localhost:8080`. As variáveis do SMTP e do `ENDERECO_PUBLICO`, descritas em [Variáveis de ambiente](#variáveis-de-ambiente), só valem no compose.

## Testes

A quantidade de testes e a cobertura de cada módulo estão em [Qualidade](#qualidade-testes-cobertura-e-sonarqube). Os testes de integração usam PostgreSQL, RabbitMQ, Redis e SeaweedFS de verdade, e os ponta a ponta chamam os serviços no ar.

### Unitários

Dentro da pasta de cada módulo em `backend/` (`compartilhado`, `servicos/autenticacao`, `servicos/videos`, `servicos/processador`, `servicos/notificacao`). Sem o ambiente no ar, os de integração e os ponta a ponta são pulados:

```sh
go test ./...
```

### Integração e ponta a ponta

Com o ambiente local no ar, os testes de integração usam um schema temporário no PostgreSQL e filas, objetos e chaves próprios no RabbitMQ, no SeaweedFS e no Redis, e os ponta a ponta chamam os serviços rodando. Dentro de `backend/servicos/<servico>` (em `backend/compartilhado`, o `.env` fica em `../../.env`):

```sh
set -a; . ../../../.env; set +a
export URL_BANCO_TESTES="postgres://administrador:${SENHA_ADMINISTRADOR_BANCO}@127.0.0.1:5432/fiapx?sslmode=disable"
export URL_RABBITMQ_TESTES="amqp://${USUARIO_RABBITMQ}:${SENHA_RABBITMQ}@127.0.0.1:5672"
export ENDERECO_ARMAZENAMENTO_TESTES=127.0.0.1:8333
export ENDERECO_REDIS_TESTES=127.0.0.1:6379
export URL_SERVICO_AUTENTICACAO=http://127.0.0.1:8080
export URL_SERVICO_VIDEOS=http://127.0.0.1:8080
export URL_MAILPIT_TESTES=http://127.0.0.1:8025
export URL_JAEGER_TESTES=http://127.0.0.1:16686
go test -cover ./...
```

Os testes ponta a ponta passam pelo nginx e contam no limite de tentativas de login. Repetir os de autenticação logo em seguida pode dar `429`: espere um pouco e rode de novo.

### Processador e página, em container

Os testes do processador que usam o ffmpeg são pulados se ele não estiver instalado na máquina. Para rodá-los com o mesmo ffmpeg da imagem, a partir da raiz do repositório:

```sh
docker run --rm --volume "$PWD:/repositorio:ro" --workdir /repositorio/backend/servicos/processador --env GOFLAGS=-buildvcs=false \
  golang:1.27.5-alpine3.25 sh -c 'apk add --no-cache "ffmpeg~9.1" && go test ./...'
```

Os testes da página usam o executor de testes do próprio Node, sem instalar pacotes. A partir da raiz do repositório:

```sh
docker run --rm --volume "$PWD/frontend:/frontend:ro" --workdir /frontend node:26.15.1-alpine3.25 node --test
```

### Infraestrutura

`infra/testes/verificar_infraestrutura.sh` faz 46 conferências do ambiente: banco, filas, armazenamento, nginx e métricas. Ele recria os containers, então não rode junto com outros testes.

### Teste de carga

Com o ambiente do compose no ar, envia 200 vídeos de 1 minuto, 50 ao mesmo tempo, e confere que nenhum se perde (RF05): todos terminam em `CONCLUIDO`, com o `.zip` completo e um único e-mail, e nada sobra nas filas. Uma segunda rodada repete o pico derrubando o serviço de vídeos, o RabbitMQ e o processador:

```sh
infra/testes/verificar_carga.sh
```

Deixa cerca de 1 GB de arquivos no SeaweedFS, que a retenção apaga em 7 dias. Não rode junto com outros testes, porque as quedas os fariam falhar.

## Scripts disponíveis

| Script | O que faz | No CI |
|---|---|---|
| [`infra/criar_arquivo_env.sh`](infra/criar_arquivo_env.sh) | Cria o `.env` com segredos aleatórios, ou acrescenta só as variáveis novas | Sim |
| [`infra/criar_videos_teste.sh`](infra/criar_videos_teste.sh) | Cria os vídeos usados no [passo a passo](#ambiente-local) | Não |
| [`infra/subir_kubernetes.sh`](infra/subir_kubernetes.sh) | Sobe ou atualiza o sistema num cluster local | Sim |
| [`infra/testes/verificar_infraestrutura.sh`](infra/testes/verificar_infraestrutura.sh) | Confere banco, filas, armazenamento, nginx e métricas | Sim |
| [`infra/testes/verificar_escala.sh`](infra/testes/verificar_escala.sh) | Prova que o processador vai de 1 a 3 réplicas e volta | Sim |
| [`infra/testes/verificar_carga.sh`](infra/testes/verificar_carga.sh) | Prova que nenhum pedido se perde num pico, nem com serviços caindo | Não |
| [`infra/testes/medir_ffmpeg.sh`](infra/testes/medir_ffmpeg.sh) | Mede o ffmpeg com um vídeo pesado de 10 minutos e 1 CPU | Quando a extração muda |

## Variáveis de ambiente

O `.env` fica só na sua máquina e nunca vai para o Git; o modelo versionado é o [`.env.example`](.env.example). O `infra/criar_arquivo_env.sh` preenche todas as obrigatórias, então **não é preciso editar nada para testar o projeto**.

| Variável | Obrigatória | Descrição |
|---|---|---|
| `SENHA_ADMINISTRADOR_BANCO` | sim | Administrador do PostgreSQL, que cria os schemas e os usuários |
| `SENHA_BANCO_AUTENTICACAO`, `SENHA_BANCO_VIDEOS` e `SENHA_BANCO_NOTIFICACAO` | sim | Usuário de banco de cada serviço |
| `USUARIO_RABBITMQ` e `SENHA_RABBITMQ` | sim | Acesso às filas e ao painel do RabbitMQ |
| `SENHA_REDIS` | sim | Cache da lista |
| `CHAVE_ACESSO_ARMAZENAMENTO` e `CHAVE_SECRETA_ARMAZENAMENTO` | sim | API S3 do SeaweedFS |
| `CHAVE_PRIVADA_TOKEN` e `CHAVE_PUBLICA_TOKEN` | sim | Par Ed25519 do token. A privada fica só com o serviço de autenticação |
| `CHAVE_LINK_DOWNLOAD` | sim | Assina os links temporários de download |
| `SENHA_GRAFANA` | sim | Usuário `admin` do painel |
| `ENDERECO_PUBLICO` | não | Endereço da página nos links dos e-mails (padrão: `http://localhost:8080`) |
| `ENDERECO_SMTP` | não | Servidor de e-mail, em `servidor:porta` (padrão: `mailpit:1025`) |
| `USUARIO_SMTP` e `SENHA_SMTP` | não | Acesso ao servidor de e-mail, sempre juntas |
| `REMETENTE_EMAIL` | não | Remetente dos e-mails (padrão: `FIAP X <nao-responda@fiapx.example>`) |

As opcionais ficam fora do `.env.example` de propósito: o script preencheria as vazias com valores aleatórios. Se mudar o `ENDERECO_PUBLICO`, rode `docker compose up --detach autenticacao notificacao`, porque os dois serviços montam links com ele.

### Limites e valores padrão

Os que têm uma variável podem mudar sem mexer no código. Acrescente a variável em `environment`, no serviço indicado do [`compose.yaml`](compose.yaml), e rode `docker compose up --detach`. Por exemplo, para guardar os arquivos por 3 dias, `PRAZO_RETENCAO: 72h` no serviço `videos`. As durações usam `h`, `m` e `s`.

| Limite | Valor | Como mudar | Origem |
|---|---|---|---|
| Tamanho máximo do vídeo | 500 MB | `TAMANHO_MAXIMO_VIDEO_BYTES`, em `videos`. O nginx e a página também têm esse limite | RL08 |
| Duração máxima do vídeo | 10 minutos, ou 600 imagens | `DURACAO_MAXIMA_VIDEO`, em `processador`. O texto do erro cita os 10 minutos | RL14 |
| Tempo do zip e do vídeo com `ERRO` guardados | 7 dias | `PRAZO_RETENCAO`, em `videos` | RL15 |
| Intervalo da limpeza periódica | 1 hora | `INTERVALO_RETENCAO`, em `videos` | [ADR-005](docs/adr/ADR-005-download-e-retencao-dos-arquivos.md) |
| Espera antes de apagar um arquivo sem registro | 1 hora | `MARGEM_OBJETOS_ORFAOS`, em `videos` | [ADR-005](docs/adr/ADR-005-download-e-retencao-dos-arquivos.md) |
| Envios ao mesmo tempo, por réplica do serviço de vídeos | 4; os demais recebem `503` com `Retry-After` | `MAXIMO_ENVIOS_SIMULTANEOS`, em `videos` | RF05 |
| Tempo máximo do ffmpeg por vídeo | 5 minutos | `TEMPO_MAXIMO_FFMPEG`, em `processador`. Precisa ficar abaixo do tempo de consumo da fila | [RFC-002](docs/rfc/RFC-002-mensageria-sem-perda-de-pedidos.md) |
| Validade do token de acesso | 60 minutos | `VALIDADE_TOKEN`, em `autenticacao` | [RFC-001](docs/rfc/RFC-001-estrategia-autenticacao.md) |
| Validade do link de senha nova | 30 minutos, mais que as novas tentativas do e-mail | `VALIDADE_LINK_SENHA`, em `autenticacao` | RL20 |
| Validade do link de download | 5 minutos | Fixo no código | [ADR-005](docs/adr/ADR-005-download-e-retencao-dos-arquivos.md) |
| Tempo máximo de um envio ou de um download | 30 minutos. Um envio de 500 MB precisa de uns 2,3 Mbit/s | Fixo no código | RL08, RF05 |
| Repetições de um envio que caiu | 3 | Fixo na página | RF01, RF05 |
| Intervalo entre as atualizações da lista | 5 segundos | Fixo na página | [ADR-002](docs/adr/ADR-002-pagina-web-sem-frameworks.md) |
| Tentativas de login e de senha nova por endereço IP | 10 por minuto, com folga de 20 seguidas | Configuração do nginx | RL18 |
| Novas tentativas das mensagens | Limite de entregas, espera e tempo de consumo de cada fila | [Regras das filas](docs/contratos.md#4-filas) | RL09 |

### Atualizar ou recriar o `.env`

- **Depois de cada `git pull`**, rode o script de novo e suba os containers outra vez. Ele acrescenta só as variáveis novas do `.env.example`, com segredos aleatórios, e não altera nenhuma das que já existem. Quando não há nada novo, ele avisa e não muda o arquivo, então pode rodar sempre:

  ```sh
  infra/criar_arquivo_env.sh
  docker compose up --detach --wait --build
  ```

- **Se o `git pull` mudou o `infra/mensageria/definicoes.json`**, recrie também o container do RabbitMQ, porque o compose não percebe a mudança. As mensagens continuam no volume:

  ```sh
  docker compose up --detach --wait --force-recreate rabbitmq
  ```

- **Se o compose recusar subir** com `defina no .env`, falta no seu `.env` a variável indicada na mensagem: rode o script.
- **Se o script recusar** por variáveis vazias, o `.env` tem linhas como `NOME=` sem valor (por exemplo, copiadas à mão do `.env.example`). Preencha ou apague essas linhas e rode de novo.
- **Para recriar o `.env` do zero**, apague também os dados locais. As senhas do PostgreSQL, do RabbitMQ e do Grafana só são aplicadas quando os volumes são criados, então senhas novas com os volumes antigos impedem os serviços de conectar e o acesso ao painel. Se você usa o Kubernetes local, apague também o cluster, com `kind delete cluster --name fiapx`:

  ```sh
  docker compose down --volumes
  rm .env
  infra/criar_arquivo_env.sh
  docker compose up --detach --wait --build
  ```

### E-mail por um servidor SMTP real

Por padrão, os e-mails ficam no Mailpit e não saem da máquina. Para usar um servidor real, que precisa oferecer STARTTLS (em geral na porta 587), acrescente ao `.env` as variáveis de SMTP da tabela e rode `docker compose up --detach notificacao`. Um servidor real costuma exigir, em `REMETENTE_EMAIL`, um endereço da própria conta.

Use aspas simples nos valores com espaço ou com `<>`, porque os testes também leem o `.env` pelo shell: `REMETENTE_EMAIL='FIAP X <avisos@exemplo.com>'`.

Sem TLS, só o Mailpit recebe e-mails. Se o outro servidor não oferecer STARTTLS, nada é enviado: o erro aparece em `docker compose logs notificacao`, o envio é repetido por cerca de 27 minutos e depois o pedido fica na fila `inspecao.mensagens-mortas`. Para voltar ao Mailpit, apague as linhas e rode o mesmo comando.

## Decisões de arquitetura

As decisões ficam na pasta [`docs/`](docs). As **RFCs** registram as escolhas mais amplas, com o problema, as alternativas e os riscos; os **ADRs** registram as decisões de arquitetura mais pontuais. A linha *Reúne*, no começo de cada um, traz os números antigos, que ainda aparecem em commits, Pull Requests e em duas migrações.

**RFCs — [`docs/rfc/`](docs/rfc)**

| RFC | Assunto |
|---|---|
| [RFC-001 — Estratégia de autenticação](docs/rfc/RFC-001-estrategia-autenticacao.md) | Como a senha é guardada, o token assinado com chave pública e a senha nova por link |
| [RFC-002 — Mensageria sem perda de pedidos](docs/rfc/RFC-002-mensageria-sem-perda-de-pedidos.md) | RabbitMQ com filas quorum, outbox, confirmações, novas tentativas e os tempos máximos |
| [RFC-003 — Escolha do banco e do armazenamento](docs/rfc/RFC-003-banco-e-armazenamento.md) | PostgreSQL com um schema por serviço, migrações em SQL e SeaweedFS para os arquivos |

**ADRs — [`docs/adr/`](docs/adr)**

| ADR | Decisão |
|---|---|
| [ADR-001 — Microsserviços em Go](docs/adr/ADR-001-microsservicos-em-go.md) | Quatro serviços com Clean Architecture, biblioteca padrão primeiro e lint no CI |
| [ADR-002 — Página web sem frameworks](docs/adr/ADR-002-pagina-web-sem-frameworks.md) | HTML, CSS e JavaScript puros, com a lista atualizada por consulta periódica |
| [ADR-003 — Padrão de comunicação](docs/adr/ADR-003-padrao-de-comunicacao.md) | REST pelo nginx para a página, eventos entre os serviços e quem pede o e-mail |
| [ADR-004 — Máquina de estados e idempotência](docs/adr/ADR-004-maquina-de-estados-e-idempotencia.md) | O status só anda para a frente, e repetir um evento não muda nada |
| [ADR-005 — Download e retenção dos arquivos](docs/adr/ADR-005-download-e-retencao-dos-arquivos.md) | Link temporário assinado e limpeza periódica |
| [ADR-006 — Controles de segurança](docs/adr/ADR-006-controles-de-seguranca.md) | O que protege o acesso, as entradas, o ffmpeg e os segredos, e as limitações aceitas |
| [ADR-007 — Observabilidade](docs/adr/ADR-007-observabilidade.md) | Prometheus, Grafana e Jaeger |
| [ADR-008 — Execução e escala automática](docs/adr/ADR-008-execucao-e-escala-automatica.md) | Docker Compose, Kubernetes local com kind e KEDA |

**Contratos — [`docs/contratos.md`](docs/contratos.md):** filas, mensagens, API e o que cada serviço guarda. Os contratos da API em OpenAPI são o [`api-autenticacao.yaml`](docs/api-autenticacao.yaml) e o [`api-videos.yaml`](docs/api-videos.yaml).

## Como contribuir

As convenções de código, testes, commits e Pull Requests estão no [`CONTRIBUTING.md`](CONTRIBUTING.md).
