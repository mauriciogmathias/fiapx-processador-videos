# Arquitetura

Documentação da arquitetura do FIAP X — Processador de Vídeos, um dos entregáveis do hackathon (PDF, p. 4).

| Documento | Conteúdo |
|---|---|
| [Diagramas C4](c4.md) | Contexto, containers e componentes de cada serviço |
| [Diagramas de sequência](sequencias.md) | Cadastro e login, envio, processamento, falhas e notificação, acompanhamento e download, limpeza periódica |
| [ADRs](../adr/README.md) | As decisões de arquitetura, com alternativas e consequências |
| [Contratos](../contratos/README.md) | Rotas (OpenAPI), eventos do RabbitMQ e modelo de dados de cada serviço |
| [Análise do projeto](../ANALISE_PROJETO.md) | Requisitos do PDF, requisitos levantados pelo grupo e plano de trabalho |

## Em uma página

O usuário envia vídeos pela página web. O **serviço de vídeos** grava cada vídeo no armazenamento de objetos (SeaweedFS), registra o status `RECEBIDO` e publica um evento pela outbox. Uma das réplicas do **processador** consome o evento, extrai 1 frame por segundo com o ffmpeg, grava o zip e publica o resultado. O serviço de vídeos atualiza o status para `CONCLUIDO` ou `ERRO` e pede ao **serviço de notificação** que avise o dono por e-mail. O **serviço de autenticação** cadastra os usuários, emite o token que os outros serviços validam e pede o e-mail com o link de senha nova.

## Como a arquitetura atende aos pontos centrais do PDF

| Requisito do PDF | Como é atendido |
|---|---|
| Processar mais de um vídeo ao mesmo tempo (RF04) | Processador sem estado, com várias réplicas e escala automática; envio de vários arquivos de uma vez |
| Não perder requisições em picos (RF05) | Envio responde `202` só depois de gravar; fila durável com outbox, confirmação de publicação, confirmação da mensagem só no fim, novas tentativas com espera e mensagens mortas ([ADR 0003](../adr/0003-mensageria-sem-perda-de-pedidos.md), [ADR 0018](../adr/0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md)) |
| Protegido por usuário e senha (RF06) | Senha com PBKDF2, token Ed25519 validado em cada serviço e rotas protegidas por padrão ([ADR 0006](../adr/0006-hash-de-senha-pbkdf2.md), [ADR 0007](../adr/0007-token-jwt-ed25519.md), [ADR 0016](../adr/0016-controles-de-seguranca.md)) |
| Listagem de status (RF07) | Máquina de estados que só anda para a frente, com polling e cache ([ADR 0004](../adr/0004-maquina-de-estados-e-idempotencia.md), [ADR 0011](../adr/0011-atualizacao-da-lista-por-polling.md)) |
| Notificação de erro e de vídeo pronto (RF08, RL19) | Pedido de notificação gravado na outbox quando o status final é confirmado ([ADR 0010](../adr/0010-notificacao-pedida-pelo-servico-de-videos.md)) |
| Persistência e escala (RT01, RT02) | PostgreSQL, armazenamento de objetos e RabbitMQ com volumes persistentes; serviços com várias réplicas ([ADR 0017](../adr/0017-armazenamento-de-objetos-seaweedfs.md), [ADR 0012](../adr/0012-banco-por-servico-e-migracoes-sql.md)) |
| Microsserviços e mensageria (RC02, RC04) | Quatro serviços em Go que se comunicam por HTTP e pelo RabbitMQ ([ADR 0001](../adr/0001-microsservicos-em-go.md)) |

## Ambientes

| Ambiente | Uso | Como roda |
|---|---|---|
| Docker Compose | Desenvolvimento do dia a dia | `compose.yaml` na raiz, todos os containers numa máquina |
| Kubernetes local (kind) | Demonstração e entrega | Manifestos em `infra/kubernetes/`, com escala automática do processador |

Detalhes em [ADR 0015](../adr/0015-docker-compose-e-kubernetes-local.md).
