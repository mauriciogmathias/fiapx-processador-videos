# FIAP X — Processador de Vídeos

Sistema de processamento de vídeos desenvolvido para o Hackathon da Fase 5 da pós-graduação POSTECH SOAT, da FIAP.

O usuário se cadastra, envia um ou mais vídeos e recebe, para cada um, um arquivo `.zip` com os frames extraídos (1 frame por segundo, em PNG). O sistema mostra o status de cada vídeo, avisa o usuário por e-mail quando o vídeo fica pronto ou falha e foi desenhado para processar vários vídeos ao mesmo tempo, escalar horizontalmente e não perder pedidos em picos de uso.

Este projeto é a evolução de um protótipo monolítico, reconstruído com microsserviços, mensageria, persistência, testes automatizados e CI/CD.

## Arquitetura

- **Microsserviços em Go:** autenticação, vídeos, processador e notificação, cada um organizado em Clean Architecture.
- **Mensageria:** RabbitMQ 4.4 com o protocolo AMQP 1.0, desacoplando o recebimento do processamento.
- **Dados:** PostgreSQL (persistência), Redis (cache) e SeaweedFS (armazenamento de objetos compatível com S3, para os vídeos e os arquivos `.zip`).
- **Interface:** página web em HTML, CSS e JavaScript.
- **Infraestrutura:** Docker Compose para desenvolvimento e Kubernetes (kind) com KEDA para demonstração da escala automática.
- **Monitoramento:** Prometheus e Grafana para as métricas, OpenTelemetry e Jaeger para o caminho de cada vídeo.
- **CI/CD:** GitHub Actions.

As decisões de projeto, com as alternativas avaliadas, estão nos [ADRs](docs/adr/README.md).

### Organização do repositório

| Pasta | Conteúdo |
|---|---|
| [`backend/`](backend) | Tudo o que é Go: os quatro serviços em `servicos/`, o módulo `compartilhado/` e a configuração do lint |
| [`frontend/`](frontend) | A página web, em HTML, CSS e JavaScript puros (`pagina/`), e os testes dela (`testes/`) |
| [`infra/`](infra) | O que serve às duas partes: criação do banco, filas do RabbitMQ, monitoramento, manifestos do Kubernetes, script do `.env` e verificações |
| [`docs/`](docs) | Arquitetura, decisões e contratos |

## Como executar

### Pré-requisitos

- Docker com Docker Compose 2.30 ou superior
- Go 1.27 ou superior, para desenvolver, rodar os testes e gerar as chaves do token no `.env`

### Ambiente local

```sh
infra/criar_arquivo_env.sh                   # cria o .env com segredos e chaves aleatórios; se ele já existe, só acrescenta as variáveis novas
docker compose up --detach --wait --build    # compila os serviços, sobe e espera todos ficarem saudáveis
infra/testes/verificar_infraestrutura.sh     # opcional: confere a infraestrutura (recria os containers)
```

Abra http://localhost:8080, crie uma conta e envie um vídeo. Os e-mails aparecem em http://127.0.0.1:8025.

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
| Processador | sem porta publicada: só consome a fila | Extrai 1 frame por segundo com o ffmpeg e gera o zip ([eventos](docs/contratos/eventos.md)). Para processar mais vídeos ao mesmo tempo: `docker compose up --detach --scale processador=3` |
| Serviço de notificação | sem porta publicada: só consome a fila | Envia os e-mails: vídeo pronto, erro no vídeo e link de senha nova ([eventos](docs/contratos/eventos.md)). O e-mail aparece no Mailpit |
| Grafana | http://127.0.0.1:3000 | Painel com vídeos, filas, tempos e e-mails. Usuário `admin`, senha em `SENHA_GRAFANA` no `.env` |
| Prometheus | http://127.0.0.1:9090 | Coleta e guarda as [métricas](docs/contratos/metricas.md) dos serviços e das filas |
| Jaeger | http://127.0.0.1:16686 | Linha do tempo de cada vídeo pelos serviços. Escolha o serviço `videos` e busque por `idVideo=<identificador>` em *Attributes*, ou cole em *Lookup by Trace ID* o `idRastro` de uma linha de log ([ADR 0022](docs/adr/0022-rastreamento-com-opentelemetry-e-jaeger.md)) |

Depois de mudar a página ou o nginx, construa a imagem de novo: `docker compose up --detach --wait --build nginx`.

Para parar: `docker compose down`. Para apagar também os dados: `docker compose down --volumes`.

### Kubernetes, com escala automática

O mesmo sistema num cluster local, em que o número de processadores acompanha o tamanho da fila, de 1 a 3 ([ADR 0023](docs/adr/0023-escala-automatica-com-keda.md)). Além do Docker, precisa do [kind](https://kind.sigs.k8s.io/) 0.32 ou superior, do `kubectl` e de um Docker com pelo menos 4 CPUs (o ideal são 6) e 5 GB de memória.

```sh
infra/criar_arquivo_env.sh           # se o .env ainda não existir
docker compose stop                  # os dois usam a porta 8080; os dados do compose ficam guardados
infra/subir_kubernetes.sh            # cria o cluster, instala o KEDA, constrói as imagens e sobe tudo
infra/testes/verificar_escala.sh     # opcional: envia 6 vídeos e confere a escala até 3 réplicas e de volta a 1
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
- **No cluster, os e-mails ficam sempre no Mailpit**, com links para `http://localhost:8080`. As variáveis opcionais do SMTP e do `ENDERECO_PUBLICO`, descritas abaixo, só valem no compose.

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
- **Para recriar o `.env` do zero**, apague também os dados locais. As senhas do PostgreSQL, do RabbitMQ e do Grafana só são aplicadas quando os volumes são criados, então senhas novas com os volumes antigos impedem os serviços de conectar e o acesso ao painel:

  ```sh
  docker compose down --volumes
  kind delete cluster --name fiapx   # só se você usa o Kubernetes local
  rm .env
  infra/criar_arquivo_env.sh
  docker compose up --detach --wait --build
  ```

### Testes

Dentro da pasta de cada módulo em `backend/` (`compartilhado`, `servicos/autenticacao`, `servicos/videos`, `servicos/processador`, `servicos/notificacao`):

```sh
go test ./...                     # unitários; os de integração e os ponta a ponta são pulados
```

Os testes do processador que usam o ffmpeg são pulados se ele não estiver instalado na máquina. Para rodá-los com o mesmo ffmpeg da imagem, a partir da raiz do repositório:

```sh
docker run --rm --volume "$PWD:/repositorio:ro" --workdir /repositorio/backend/servicos/processador --env GOFLAGS=-buildvcs=false \
  golang:1.27.5-alpine3.25 sh -c 'apk add --no-cache "ffmpeg~9.1" && go test ./...'
```

Com o ambiente local no ar, os testes de integração usam um schema temporário no PostgreSQL e filas, objetos e chaves próprios no RabbitMQ, no SeaweedFS e no Redis, e os ponta a ponta chamam os serviços rodando:

```sh
set -a; . ../../../.env; set +a   # a partir de backend/servicos/<servico> (em backend/compartilhado: . ../../.env)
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

Os testes ponta a ponta passam pelo nginx e contam no limite de tentativas de login. Antes de repetir os de autenticação, espere uns 2 minutos, senão eles recebem `429`.

Os testes da página usam o executor de testes do próprio Node, sem instalar pacotes. A partir da raiz do repositório:

```sh
docker run --rm --volume "$PWD/frontend:/frontend:ro" --workdir /frontend node:26.15.1-alpine3.25 node --test
```

Para medir o ffmpeg com um vídeo pesado de 10 minutos e 1 CPU, o que leva de 3 a 5 minutos, conforme a máquina: `infra/testes/medir_ffmpeg.sh`.

#### Teste de carga

Com o ambiente do compose no ar, envia 200 vídeos de 1 minuto, 50 ao mesmo tempo, e confere que nenhum se perde (RF05): todos terminam em `CONCLUIDO`, com o `.zip` completo e um único e-mail, e nada sobra nas filas. Uma segunda rodada repete o pico derrubando o serviço de vídeos, o RabbitMQ e o processador:

```sh
infra/testes/verificar_carga.sh
```

Leva uns 5 minutos e deixa cerca de 1 GB de arquivos no SeaweedFS, que a retenção apaga em 7 dias. Não rode junto com outros testes, porque as quedas os fariam falhar.

### Imagens publicadas

Cada merge na `main` roda todas as verificações e publica as imagens no GitHub Container Registry, para Linux x64 e arm64:

- `ghcr.io/mauriciogmathias/fiapx-autenticacao`
- `ghcr.io/mauriciogmathias/fiapx-videos`
- `ghcr.io/mauriciogmathias/fiapx-processador`
- `ghcr.io/mauriciogmathias/fiapx-notificacao`
- `ghcr.io/mauriciogmathias/fiapx-pagina` (nginx com a página)

A tag `latest` é a última versão da `main`, e a `sha-<commit>` aponta sempre para o mesmo commit.

### Endereço da página nos e-mails

Os links dos e-mails de senha nova e de vídeo pronto apontam para `http://localhost:8080`. Se a página estiver em outro endereço, acrescente `ENDERECO_PUBLICO` ao `.env`, por exemplo `ENDERECO_PUBLICO=https://fiapx.example`, e rode `docker compose up --detach autenticacao notificacao`. Como é opcional, ela fica fora do `.env.example`.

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

- [Arquitetura](docs/arquitetura/README.md): diagramas C4 e de sequência
- [Decisões de arquitetura (ADRs)](docs/adr/README.md)
- [Contratos](docs/contratos/README.md): rotas (OpenAPI), eventos, métricas e modelo de dados
