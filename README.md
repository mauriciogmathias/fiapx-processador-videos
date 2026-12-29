# FIAP X — Processador de Vídeos

[![Quality Gate](https://sonarcloud.io/api/project_badges/measure?project=mauriciogmathias_fiapx-processador-videos&metric=alert_status)](https://sonarcloud.io/summary/overall?id=mauriciogmathias_fiapx-processador-videos&branch=main)
[![Publicação](https://github.com/mauriciogmathias/fiapx-processador-videos/actions/workflows/publicacao.yaml/badge.svg?branch=main)](https://github.com/mauriciogmathias/fiapx-processador-videos/actions/workflows/publicacao.yaml)

Sistema de processamento de vídeos desenvolvido para o Hackathon da Fase 5 da pós-graduação POSTECH SOAT, da FIAP.

O usuário envia um ou mais vídeos e recebe, para cada um, um `.zip` com **uma imagem por segundo**. Ele acompanha o status na página e recebe um e-mail quando o vídeo fica pronto ou falha. O projeto parte de um protótipo monolítico, de um arquivo só, e o reconstrói em **quatro microsserviços em Go**, ligados por **RabbitMQ**, com escala automática e sem perder pedidos em picos.

![Página "Meus vídeos", com vídeos em cada status](docs/imagens/videos.png)

**Para testar na sua máquina**, siga o [passo a passo](#como-executar), que parte do zero.

## Índice

- [A solução](#a-solução)
  - [Como o enunciado foi atendido](#como-o-enunciado-foi-atendido)
  - [O que mudou em relação ao protótipo](#o-que-mudou-em-relação-ao-protótipo)
  - [Diagrama geral](#diagrama-geral)
  - [Por que esta divisão](#por-que-esta-divisão)
  - [Tecnologias](#tecnologias)
  - [O caminho de um vídeo](#o-caminho-de-um-vídeo)
  - [Por que nenhum pedido se perde](#por-que-nenhum-pedido-se-perde)
  - [Escala automática](#escala-automática)
  - [Segurança](#segurança)
  - [Observabilidade](#observabilidade)
  - [Qualidade](#qualidade)
  - [CI/CD](#cicd)
- [Por dentro do código](#por-dentro-do-código)
  - [Organização do repositório](#organização-do-repositório)
  - [Clean Architecture](#clean-architecture)
  - [Banco de dados e scripts de criação](#banco-de-dados-e-scripts-de-criação)
  - [API](#api)
- [Como executar](#como-executar)
  - [Pré-requisitos](#pré-requisitos)
  - [Ambiente local](#ambiente-local)
  - [Se algo der errado](#se-algo-der-errado)
  - [Endereços e componentes](#endereços-e-componentes)
  - [Kubernetes, com escala automática](#kubernetes-com-escala-automática)
- [Como testar](#como-testar)
  - [Teste de carga](#teste-de-carga)
- [Configurações opcionais](#configurações-opcionais)
  - [Variáveis de ambiente (`.env`)](#variáveis-de-ambiente-env)
  - [Endereço da página nos e-mails](#endereço-da-página-nos-e-mails)
  - [E-mail por um servidor SMTP real](#e-mail-por-um-servidor-smtp-real)
- [Documentação](#documentação)

## A solução

### Como o enunciado foi atendido

| Requisito do enunciado | Como foi atendido |
|---|---|
| Enviar um vídeo e baixar as imagens num `.zip` (RF01 a RF03) | Página com envio de vários arquivos, progresso, status e download |
| Processar mais de um vídeo ao mesmo tempo (RF04) | O Docker Compose sobe dois processadores. No Kubernetes, o número deles [acompanha a fila](#escala-automática) |
| Não perder requisições em picos (RF05) | Fila durável, outbox e confirmação em cada passo. Um [teste de carga](#teste-de-carga) envia 200 vídeos e derruba serviços no meio: todos concluem |
| Proteção por usuário e senha (RF06) | Cadastro e login próprios. Toda rota de vídeos exige o token do usuário |
| Listagem de status dos vídeos (RF07) | Página "Meus vídeos", que se atualiza sozinha. Cada usuário só vê os seus |
| Notificação em caso de erro (RF08) | E-mail com o motivo. Também há aviso quando o vídeo fica pronto |
| Persistir os dados (RT01) | PostgreSQL para os registros, SeaweedFS para os arquivos e RabbitMQ para as mensagens, todos com volumes |
| Arquitetura escalável (RT02) | Serviços sem estado, com réplicas, no Docker Compose ou no Kubernetes |
| Versionamento no GitHub (RT03) | Este repositório, com `main` e `develop` protegidas e mudanças só por Pull Request |
| Testes de qualidade (RT04) | 765 testes automatizados, mais os de infraestrutura, carga e escala ([números](#qualidade)) |
| CI/CD (RT05) | GitHub Actions testa cada PR e publica as imagens a cada merge na `main` |
| Microsserviços e mensageria (p. 2) | Quatro serviços, que conversam por eventos no RabbitMQ |
| Stack recomendada (p. 3) | Usada por inteiro: Docker, Kubernetes, RabbitMQ, PostgreSQL, Redis, Prometheus, Grafana e GitHub Actions |
| **Entregável:** documentação da arquitetura | [Diagramas C4 e de sequência](docs/arquitetura/README.md) e [23 decisões registradas](docs/adr/README.md) |
| **Entregável:** script de criação do banco e dos recursos | [Banco de dados e scripts de criação](#banco-de-dados-e-scripts-de-criação) |

Os códigos (RF, RT, RL) aparecem nos testes, nos commits e nas decisões. A lista completa, com os requisitos levantados pelo grupo, está em [Requisitos](docs/requisitos.md).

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

Em rosa, os quatro microsserviços; em azul, onde ficam os dados. O PostgreSQL é um só, com um schema para cada serviço. Os quatro serviços também enviam métricas ao Prometheus e rastros ao Jaeger, que ficam fora do desenho para ele continuar legível. O KEDA só existe no Kubernetes; no Docker Compose, sobem dois processadores.

As filas *quorum* do RabbitMQ gravam cada mensagem em disco e limitam quantas vezes ela pode ser tentada.

Nenhum serviço acessa o banco de outro: o que um precisa saber do outro chega por evento. O processador nem tem banco. Ele recebe o identificador do vídeo e onde está o arquivo, e por isso pode ganhar réplicas à vontade.

Os níveis de contexto, containers e componentes estão nos [diagramas C4](docs/arquitetura/c4.md).

### Por que esta divisão

Cada serviço muda, falha e escala por um motivo diferente:

- **Autenticação** cuida das contas e é o único que conhece senhas e a chave que assina os tokens.
- **Vídeos** é o dono do ciclo de vida: recebe o arquivo, guarda o status e entrega o `.zip`.
- **Processador** faz o trabalho pesado. Isolado, pode ocupar toda a CPU ou cair sem afetar quem está enviando ou consultando.
- **Notificação** depende de um servidor de e-mail externo. Se ele sair do ar, os avisos esperam na fila, com novas tentativas por cerca de 27 minutos, e nada mais para.

### Tecnologias

| Escolha | Por quê |
|---|---|
| **Go**, quase só com a biblioteca padrão | A linguagem do protótipo. Gera imagens pequenas, e a biblioteca padrão já traz HTTP, zip, criptografia e execução do ffmpeg ([ADR 0001](docs/adr/0001-microsservicos-em-go.md)) |
| **HTML, CSS e JavaScript puros** | A interface tem poucas telas. Sem framework, não há etapa de build nem dependências para manter ([ADR 0002](docs/adr/0002-interface-web-sem-frameworks.md)) |
| **RabbitMQ 4.4**, com filas quorum e AMQP 1.0 | Filas duráveis com limite de entregas, espera entre tentativas e mensagens mortas já prontos ([ADR 0003](docs/adr/0003-mensageria-sem-perda-de-pedidos.md), [ADR 0018](docs/adr/0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md)) |
| **PostgreSQL 18** | Transações: o status e o evento são gravados juntos, ou nenhum dos dois ([ADR 0012](docs/adr/0012-banco-por-servico-e-migracoes-sql.md)) |
| **Redis 8** | Cache da lista, a consulta mais frequente. Se cair, a lista vem do banco |
| **SeaweedFS** | Armazenamento de objetos compatível com S3, no lugar do MinIO, que foi descontinuado ([ADR 0017](docs/adr/0017-armazenamento-de-objetos-seaweedfs.md)) |
| **nginx** | Uma entrada só: entrega a página, encaminha a API e limita tamanho e tentativas ([ADR 0008](docs/adr/0008-nginx-como-proxy-reverso.md)) |
| **Kubernetes (kind) e KEDA** | Escala pelo tamanho da fila, que mostra a demanda melhor que a CPU ([ADR 0023](docs/adr/0023-escala-automatica-com-keda.md)) |
| **Prometheus, Grafana e Jaeger** | Métricas, painéis e o caminho de cada vídeo ([ADR 0021](docs/adr/0021-metricas-com-prometheus-e-grafana.md), [ADR 0022](docs/adr/0022-rastreamento-com-opentelemetry-e-jaeger.md)) |
| **GitHub Actions, GHCR e SonarQube Cloud** | Testes, publicação das imagens e análise de qualidade a cada mudança |

### O caminho de um vídeo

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

O status só anda para a frente:

```mermaid
stateDiagram-v2
    direction LR
    [*] --> RECEBIDO: vídeo gravado
    RECEBIDO --> PROCESSANDO: réplica livre
    PROCESSANDO --> CONCLUIDO: zip pronto
    PROCESSANDO --> ERRO: arquivo ilegível ou tentativas esgotadas
    CONCLUIDO --> [*]
    ERRO --> [*]
```

Se o resultado chegar antes do aviso de `PROCESSANDO`, o vídeo pula essa etapa, para nunca ficar preso. Um evento repetido ou atrasado não muda um status final. Os fluxos completos, com as falhas, estão nos [diagramas de sequência](docs/arquitetura/sequencias.md), e o formato de cada mensagem, em [Eventos](docs/contratos/eventos.md).

### Por que nenhum pedido se perde

Entre "vídeo aceito" e "zip pronto", há vários pontos em que um pedido poderia sumir. Cada um tem a sua proteção:

| E se… | O que acontece |
|---|---|
| a conexão do usuário cair no meio do envio | A página recomeça sozinha, até 3 vezes. Cada envio tem um código único, então repetir nunca cria um segundo vídeo |
| o serviço cair entre gravar no banco e publicar o evento | O evento é gravado na mesma transação do vídeo (**outbox**) e publicado quando o serviço volta |
| o RabbitMQ reiniciar | As filas e as mensagens são duráveis, e só conta como publicada a mensagem que ele confirmou |
| o processador cair no meio de um vídeo | A mensagem só é confirmada no fim. Sem confirmação, ela volta para a fila |
| a falha for temporária | São até 4 tentativas, com espera crescente entre elas |
| todas as tentativas falharem | A mensagem vai para a fila de mensagens mortas, o vídeo vira `ERRO` e o usuário é avisado |
| a mesma mensagem chegar duas vezes | Todo consumidor é **idempotente**: um evento repetido não muda o resultado nem gera outro aviso. A única exceção é uma queda bem no meio do envio do e-mail ([ADR 0004](docs/adr/0004-maquina-de-estados-e-idempotencia.md)) |
| chegarem envios demais | O serviço de vídeos recebe 4 por vez e pede aos outros que tentem em 5 s, o que a página faz sozinha |

A prova está no [teste de carga](#teste-de-carga): 200 vídeos, 50 enviados ao mesmo tempo, com o serviço de vídeos, o RabbitMQ e o processador derrubados no meio. Todos terminam em `CONCLUIDO`, com um único e-mail cada.

### Escala automática

No Docker Compose, sobem dois processadores, e o número muda com `--scale`. No Kubernetes, ele muda sozinho: o **KEDA** lê o tamanho da fila e mantém uma réplica do processador por vídeo, de 1 a 3. Medido com 6 vídeos de 3 minutos enviados juntos, pelo `infra/testes/verificar_escala.sh`:

| | Mac (arm64) | CI (Linux x64) |
|---|---|---|
| Chegou a 3 réplicas | 14 s | 21 s |
| Concluiu os 6 vídeos | 30 s | 68 s |
| Voltou a 1 réplica | 87 s | 125 s |

Reduzir não interrompe nenhum vídeo: a réplica que está no meio de um tem até 10 minutos para terminar. O CI repete essa prova, num cluster criado do zero, a cada mudança no código.

### Segurança

- **Senhas** guardadas com PBKDF2 (600 mil iterações), e token de acesso assinado com Ed25519, válido por 60 minutos.
- **Toda rota de vídeos exige o token**, menos a do link temporário de download. O vídeo de outro usuário responde "não encontrado".
- **Limite de tentativas** de login e de senha nova por endereço IP.
- **Arquivos conferidos pelo conteúdo**, não só pela extensão. O nome enviado nunca vira caminho no servidor.
- **Download por link temporário** assinado, que vale 5 minutos e serve só para aquele vídeo.
- **Uma única entrada:** no cluster, só o nginx é acessível de fora. Cada serviço usa um usuário de banco restrito ao próprio schema.
- **Nenhum segredo no repositório:** um script gera senhas e chaves aleatórias em cada máquina.

As escolhas e as limitações aceitas, como o uso só de HTTP em `localhost`, estão no [ADR 0016](docs/adr/0016-controles-de-seguranca.md).

### Observabilidade

O **Grafana** abre no painel do sistema: vídeos por status, tamanho das filas, tempo de processamento, réplicas, e-mails e respostas da API. Aqui, durante o [teste de carga](#teste-de-carga), com os dois picos de 200 vídeos. No segundo, os serviços caem no meio, e os gráficos mostram a falha e a recuperação:

![Painel do Grafana durante o teste de carga](docs/imagens/grafana.png)

O **Jaeger** mostra o caminho de cada vídeo pelos serviços, do envio ao e-mail, com o tempo de cada etapa:

![Linha do tempo de um vídeo no Jaeger](docs/imagens/jaeger.png)

Os logs de um vídeo levam o identificador do rastro dele (`idRastro`), então dá para ir do log à linha do tempo. As métricas estão descritas em [Métricas](docs/contratos/metricas.md).

### Qualidade

| Módulo | Testes | Cobertura |
|---|---|---|
| Autenticação | 131 | 78,8% |
| Vídeos | 291 | 86,5% |
| Processador | 91 | 81,1% |
| Notificação | 60 | 78,8% |
| Compartilhado | 122 | 75,5% |
| Página web (regras e comunicação com a API) | 70 | 98,8% |

São testes unitários, de integração, com PostgreSQL, RabbitMQ, Redis e SeaweedFS de verdade, e ponta a ponta, com todos os serviços no ar. Medido em 28/12/2026; o CI mostra a cobertura atual de cada módulo no resumo de cada execução.

Além deles:

| Verificação | O que prova | No CI |
|---|---|---|
| `verificar_infraestrutura.sh` | 46 conferências do ambiente: banco, filas, armazenamento, nginx e métricas | Sim |
| `verificar_escala.sh` | O processador vai de 1 a 3 réplicas e volta | Sim |
| `verificar_carga.sh` | Nenhum pedido se perde num pico, nem com serviços caindo | Não: derruba containers de propósito |

O código segue o `golangci-lint`, e cada PR passa pelo [SonarQube Cloud](https://sonarcloud.io/summary/overall?id=mauriciogmathias_fiapx-processador-videos&branch=main).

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

Cada PR roda as verificações das partes que ele muda, e o Sonar. Na `main` rodam todas, e só então as imagens são publicadas:

- `ghcr.io/mauriciogmathias/fiapx-autenticacao`
- `ghcr.io/mauriciogmathias/fiapx-videos`
- `ghcr.io/mauriciogmathias/fiapx-processador`
- `ghcr.io/mauriciogmathias/fiapx-notificacao`
- `ghcr.io/mauriciogmathias/fiapx-pagina` (nginx com a página)

A tag `latest` é a última versão da `main`, e a `sha-<commit>` aponta sempre para o mesmo commit. O sistema roda localmente, sem nuvem: custa zero, e qualquer pessoa o reproduz por inteiro ([ADR 0015](docs/adr/0015-docker-compose-e-kubernetes-local.md)).

## Por dentro do código

### Organização do repositório

| Pasta | Conteúdo |
|---|---|
| [`backend/`](backend) | Tudo o que é Go: os quatro serviços em `servicos/`, o módulo `compartilhado/` e a configuração do lint |
| [`frontend/`](frontend) | A página web, em HTML, CSS e JavaScript puros (`pagina/`), e os testes dela (`testes/`) |
| [`infra/`](infra) | O que serve às duas partes: criação do banco, filas do RabbitMQ, monitoramento, manifestos do Kubernetes, script do `.env` e verificações |
| [`docs/`](docs) | Requisitos, arquitetura, decisões e contratos |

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

As dependências apontam sempre para dentro. Os casos de uso só conhecem interfaces, e os adaptadores as implementam. Por isso as regras são testadas sem banco nem fila, e trocar uma tecnologia só mexe no adaptador dela.

Na página vale a mesma ideia: `regras/` não toca na tela nem na API, `tela/` desenha e `servico.js` conversa com o servidor.

### Banco de dados e scripts de criação

```mermaid
erDiagram
    usuarios ||--o| recuperacoes_senha : "pede"
    usuarios ||..o{ videos : "envia (referência lógica)"
    videos ||..o{ outbox : "gera eventos"
    videos ||..o| notificacoes_enviadas : "gera um aviso"

    usuarios {
        uuid id PK
        text nome_usuario UK
        text email UK
        text hash_senha
    }
    recuperacoes_senha {
        uuid id_usuario PK, FK
        text hash_codigo UK
        timestamptz expira_em
    }
    videos {
        uuid id PK
        uuid id_usuario
        uuid codigo_envio "unico por usuario"
        text status
        integer quantidade_frames
        text codigo_motivo_erro
    }
    outbox {
        uuid id PK
        text chave_roteamento
        jsonb conteudo
        timestamptz publicado_em
    }
    notificacoes_enviadas {
        uuid id_notificacao PK
        timestamptz enviada_em
    }
```

As linhas tracejadas são ligações sem chave estrangeira. Entre serviços elas nem seriam possíveis: cada um só acessa o próprio schema. As colunas completas estão no [modelo de dados](docs/contratos/modelo-de-dados.md).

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

### API

Tudo passa por `http://localhost:8080`. As rotas com 🔒 exigem o cabeçalho `Authorization: Bearer <token>`.

| Método | Rota | O que faz |
|---|---|---|
| `POST` | `/api/autenticacao/cadastro` | Cria a conta e já devolve o token |
| `POST` | `/api/autenticacao/login` | Devolve o token |
| `POST` | `/api/autenticacao/recuperacao-senha` | Envia por e-mail o link de senha nova |
| `POST` | `/api/autenticacao/nova-senha` | Troca a senha com o código do link |
| `POST` 🔒 | `/api/videos` | Recebe um vídeo e responde `202` |
| `GET` 🔒 | `/api/videos` | Lista os vídeos do usuário, com o status |
| `POST` 🔒 | `/api/videos/{idVideo}/link-download` | Gera o link temporário do `.zip` |
| `GET` | `/api/videos/{idVideo}/arquivo` | Baixa o `.zip`, com o token do link |

Os corpos, os códigos de erro e os exemplos estão no OpenAPI de [autenticação](docs/contratos/openapi/autenticacao.yaml) e de [vídeos](docs/contratos/openapi/videos.yaml). Para testar pela linha de comando, rode isto com o [sistema no ar](#ambiente-local), dentro da pasta do projeto. Se repetir, troque o nome e o e-mail, porque a conta já existe:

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

Na primeira vez, ele baixa e compila tudo, por isso demora mais que nas seguintes. O comando termina sozinho quando os 14 containers estão `Healthy`. Para conferir a qualquer momento: `docker compose ps`.

**4. Use a página**

Primeiro, prepare os vídeos de teste numa pasta fácil de achar: um de 1 minuto, que já vem no repositório, um estragado, para testar o erro, dois longos, de quase 10 minutos, criados pelo próprio sistema, e um arquivo que não é vídeo:

```sh
mkdir -p ~/videos-fiapx
cp backend/servicos/videos/testes/pontaaponta/testdata/video_um_minuto.mp4 ~/videos-fiapx/aula.mp4
head -c 2000 ~/videos-fiapx/aula.mp4 >~/videos-fiapx/estragado.mp4
docker compose exec -T processador sh -c '
  ffmpeg -v error -f lavfi -i testsrc=duration=59:size=1920x1080:rate=60 -c:v libx264 -preset ultrafast -pix_fmt yuv420p /tmp/minuto.mp4
  ffmpeg -v error -stream_loop 9 -i /tmp/minuto.mp4 -c copy /tmp/longo.mp4
  cat /tmp/longo.mp4
  rm /tmp/minuto.mp4 /tmp/longo.mp4' </dev/null >~/videos-fiapx/longo_1.mp4
cp ~/videos-fiapx/longo_1.mp4 ~/videos-fiapx/longo_2.mp4
echo 'isto não é um vídeo' >~/videos-fiapx/documento.txt
```

Agora abra essa pasta numa janela. No macOS, `open ~/videos-fiapx`. No Windows, `(cd ~/videos-fiapx && explorer.exe .)`. No Linux, `xdg-open ~/videos-fiapx`.

Abra também **http://localhost:8080** no navegador e siga a tabela, arrastando os arquivos da pasta para a página:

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

**5. Veja o sistema por dentro**

| Abra | O que ver |
|---|---|
| http://127.0.0.1:3000 | O painel do **Grafana**, com vídeos, filas e tempos. Usuário `admin`; a senha é o que vem depois do `=` em `grep SENHA_GRAFANA .env` |
| http://127.0.0.1:16686 | O **Jaeger**. Em *Service*, escolha `videos` e clique em *Find Traces*: cada `POST /api/videos` é o caminho completo de um vídeo |
| http://127.0.0.1:15672 | O painel do **RabbitMQ**, com as filas na aba *Queues and Streams*. Usuário e senha são o que vem depois do `=` em `grep RABBITMQ .env` |

**6. Quando terminar**

Escolha conforme o que quiser. Para limpar tudo, use os dois últimos:

| Para | Comando |
|---|---|
| Parar e guardar tudo | `docker compose stop`. Para voltar: `docker compose start --wait` |
| Apagar tudo, inclusive contas e vídeos | `docker compose down --volumes` |
| Apagar os vídeos de teste da sua pasta | `rm -r ~/videos-fiapx` |

Para ver a escala automática, siga para [Kubernetes](#kubernetes-com-escala-automática). Para ver o sistema resistir a quedas, rode o [teste de carga](#teste-de-carga).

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

### Endereços e componentes

| Componente | Endereço nesta máquina | Uso |
|---|---|---|
| nginx | http://localhost:8080 | Única entrada da aplicação: entrega a página, que vai dentro da imagem, e encaminha a API |
| PostgreSQL 18 | `127.0.0.1:5432`, banco `fiapx` | Um schema e um usuário por serviço |
| RabbitMQ 4.4 | `127.0.0.1:5672` (AMQP) e http://127.0.0.1:15672 (painel) | Usuário e senha no `.env` |
| Redis 8 | `127.0.0.1:6379` | Cache da listagem, com senha |
| SeaweedFS | http://127.0.0.1:8333 (API S3) | Bucket `fiapx-arquivos` |
| Mailpit | `127.0.0.1:1025` (SMTP) e http://127.0.0.1:8025 (caixa de entrada) | E-mails de teste |
| Serviço de autenticação | http://localhost:8080/api/autenticacao, pelo nginx | Cadastro, login e senha nova ([contrato](docs/contratos/openapi/autenticacao.yaml)) |
| Serviço de vídeos | http://localhost:8080/api/videos, pelo nginx | Envio, status e download dos vídeos, e a limpeza dos arquivos vencidos ([contrato](docs/contratos/openapi/videos.yaml)) |
| Processador | sem porta publicada: só consome a fila | Extrai 1 frame por segundo com o ffmpeg e gera o zip ([eventos](docs/contratos/eventos.md)). Sobem dois, cada um com um vídeo por vez. Para mudar: `docker compose up --detach --scale processador=3` |
| Serviço de notificação | sem porta publicada: só consome a fila | Envia os e-mails: vídeo pronto, erro no vídeo e link de senha nova ([eventos](docs/contratos/eventos.md)). O e-mail aparece no Mailpit |
| Grafana | http://127.0.0.1:3000 | Painel com vídeos, filas, tempos e e-mails. Usuário `admin`, senha em `SENHA_GRAFANA` no `.env` |
| Prometheus | http://127.0.0.1:9090 | Coleta e guarda as [métricas](docs/contratos/metricas.md) dos serviços e das filas |
| Jaeger | http://127.0.0.1:16686 | Linha do tempo de cada vídeo pelos serviços. Escolha o serviço `videos` e busque por `idVideo=<identificador>` em *Attributes*, ou cole em *Lookup by Trace ID* o `idRastro` de uma linha de log ([ADR 0022](docs/adr/0022-rastreamento-com-opentelemetry-e-jaeger.md)) |

Depois de mudar a página ou o nginx, construa a imagem de novo: `docker compose up --detach --wait --build nginx`.

### Kubernetes, com escala automática

O mesmo sistema num cluster local, em que o número de processadores acompanha o tamanho da fila, de 1 a 3 ([ADR 0023](docs/adr/0023-escala-automatica-com-keda.md)). Além do Docker, precisa do [kind](https://kind.sigs.k8s.io/) 0.32 ou superior, do [`kubectl`](https://kubernetes.io/docs/tasks/tools/) e de um Docker com pelo menos 4 CPUs (o ideal são 6) e 5 GB de memória.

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
- **No cluster, os e-mails ficam sempre no Mailpit**, com links para `http://localhost:8080`. As variáveis do SMTP e do `ENDERECO_PUBLICO`, descritas em [Configurações opcionais](#configurações-opcionais), só valem no compose.

## Como testar

Dentro da pasta de cada módulo em `backend/` (`compartilhado`, `servicos/autenticacao`, `servicos/videos`, `servicos/processador`, `servicos/notificacao`), este comando roda os unitários. Os de integração e os ponta a ponta são pulados:

```sh
go test ./...
```

Os testes do processador que usam o ffmpeg são pulados se ele não estiver instalado na máquina. Para rodá-los com o mesmo ffmpeg da imagem, a partir da raiz do repositório:

```sh
docker run --rm --volume "$PWD:/repositorio:ro" --workdir /repositorio/backend/servicos/processador --env GOFLAGS=-buildvcs=false \
  golang:1.27.5-alpine3.25 sh -c 'apk add --no-cache "ffmpeg~9.1" && go test ./...'
```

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

Para conferir a infraestrutura (banco, filas, armazenamento, nginx e métricas), o que recria os containers: `infra/testes/verificar_infraestrutura.sh`.

Os testes ponta a ponta passam pelo nginx e contam no limite de tentativas de login. Repetir os de autenticação logo em seguida pode dar `429`: espere um pouco e rode de novo.

Os testes da página usam o executor de testes do próprio Node, sem instalar pacotes. A partir da raiz do repositório:

```sh
docker run --rm --volume "$PWD/frontend:/frontend:ro" --workdir /frontend node:26.15.1-alpine3.25 node --test
```

Para medir o ffmpeg com um vídeo pesado de 10 minutos e 1 CPU: `infra/testes/medir_ffmpeg.sh`.

### Teste de carga

Com o ambiente do compose no ar, envia 200 vídeos de 1 minuto, 50 ao mesmo tempo, e confere que nenhum se perde (RF05): todos terminam em `CONCLUIDO`, com o `.zip` completo e um único e-mail, e nada sobra nas filas. Uma segunda rodada repete o pico derrubando o serviço de vídeos, o RabbitMQ e o processador:

```sh
infra/testes/verificar_carga.sh
```

Deixa cerca de 1 GB de arquivos no SeaweedFS, que a retenção apaga em 7 dias. Não rode junto com outros testes, porque as quedas os fariam falhar.

## Configurações opcionais

Nada aqui é necessário para testar o projeto. Volte a esta parte quando atualizar o código, tiver um problema com o `.env` ou quiser usar outro endereço ou um e-mail de verdade.

### Variáveis de ambiente (`.env`)

O `.env` fica só na sua máquina e nunca vai para o Git; o modelo versionado é o `.env.example`. O `infra/criar_arquivo_env.sh` cria o `.env` com segredos aleatórios e o par de chaves do token. O mesmo arquivo serve para o compose e para os testes.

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

### Endereço da página nos e-mails

Os links dos e-mails apontam para `http://localhost:8080`. Se a página estiver em outro endereço, acrescente `ENDERECO_PUBLICO` ao `.env`, por exemplo `ENDERECO_PUBLICO=https://fiapx.example`, e rode `docker compose up --detach autenticacao notificacao`. Como é opcional, ela fica fora do `.env.example`.

### E-mail por um servidor SMTP real

Por padrão, os e-mails ficam no Mailpit e não saem da máquina. Para usar um servidor real, que precisa oferecer STARTTLS (em geral na porta 587), acrescente estas linhas ao `.env` e rode `docker compose up --detach notificacao`:

| Variável | Uso |
|---|---|
| `ENDERECO_SMTP` | `servidor:porta`; padrão `mailpit:1025` |
| `USUARIO_SMTP` e `SENHA_SMTP` | Opcionais, sempre juntas. A senha nunca deve ir para o Git |
| `REMETENTE_EMAIL` | Opcional; padrão `FIAP X <nao-responda@fiapx.example>`. Um servidor real costuma exigir um endereço da própria conta |

Use aspas simples nos valores com espaço ou com `<>`, porque os testes também leem o `.env` pelo shell: `REMETENTE_EMAIL='FIAP X <avisos@exemplo.com>'`.

Sem TLS, só o Mailpit recebe e-mails. Se o outro servidor não oferecer STARTTLS, nada é enviado: o erro aparece em `docker compose logs notificacao`, o envio é repetido por cerca de 27 minutos e depois o pedido fica na fila `inspecao.mensagens-mortas`.

Elas ficam fora do `.env.example` de propósito: o `infra/criar_arquivo_env.sh` preencheria as vazias com valores aleatórios. Para voltar ao Mailpit, apague as linhas e rode o mesmo comando.

## Documentação

| Documento | Conteúdo |
|---|---|
| [Requisitos](docs/requisitos.md) | O enunciado e os requisitos levantados pelo grupo, com onde cada um foi atendido |
| [Arquitetura](docs/arquitetura/README.md) | Diagramas C4 e de sequência |
| [Decisões de arquitetura (ADRs)](docs/adr/README.md) | O contexto, as alternativas e as consequências de cada escolha |
| [Contratos](docs/contratos/README.md) | Rotas (OpenAPI), eventos, métricas e modelo de dados |
| [Como contribuir](CONTRIBUTING.md) | Convenções de código, testes, commits e Pull Requests |
