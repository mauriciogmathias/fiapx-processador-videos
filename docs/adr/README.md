<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · **Decisões**

# Decisões de arquitetura (ADRs)

O porquê de cada escolha importante: o contexto, o que foi decidido, as alternativas avaliadas e as consequências. ADR é a sigla em inglês de *registro de decisão de arquitetura*.

## Serviços e infraestrutura

| ADR | Decisão | Status |
|---|---|---|
| [0001](0001-microsservicos-em-go.md) | Microsserviços em Go, priorizando a biblioteca padrão | Aceita |
| [0008](0008-nginx-como-proxy-reverso.md) | nginx como proxy reverso | Aceita, revisada em 23/12/2026 |
| [0015](0015-docker-compose-e-kubernetes-local.md) | Docker Compose e Kubernetes local com kind | Aceita, revisada em 23/12/2026 |
| [0023](0023-escala-automatica-com-keda.md) | Escala automática do processador com KEDA | Aceita |

## Mensageria e confiabilidade

| ADR | Decisão | Status |
|---|---|---|
| [0003](0003-mensageria-sem-perda-de-pedidos.md) | RabbitMQ com filas quorum, outbox e confirmação de publicação | Aceita, revisada em 28/12/2026; novas tentativas substituídas pela 0018 |
| [0004](0004-maquina-de-estados-e-idempotencia.md) | Máquina de estados só para a frente e idempotência por serviço | Aceita, revisada em 28/12/2026 |
| [0010](0010-notificacao-pedida-pelo-servico-de-videos.md) | Notificação pedida pelo serviço de vídeos | Aceita, revisada em 22/12/2026 |
| [0018](0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md) | Cliente AMQP 1.0 e espera embutida nas novas tentativas | Aceita, revisada em 23/12/2026 |

## Dados e arquivos

| ADR | Decisão | Status |
|---|---|---|
| [0012](0012-banco-por-servico-e-migracoes-sql.md) | Banco por serviço e migrações em SQL puro | Aceita |
| [0013](0013-retencao-por-rotina-periodica.md) | Retenção por rotina periódica | Aceita, revisada em 28/12/2026 |
| [0017](0017-armazenamento-de-objetos-seaweedfs.md) | Armazenamento de objetos com SeaweedFS | Aceita |
| [0005](0005-armazenamento-de-objetos-minio.md) | MinIO para vídeos e zips | Substituída pela 0017 |

## Segurança

| ADR | Decisão | Status |
|---|---|---|
| [0006](0006-hash-de-senha-pbkdf2.md) | Senha com PBKDF2-HMAC-SHA256 | Aceita |
| [0007](0007-token-jwt-ed25519.md) | Token JWT assinado com Ed25519 | Aceita, revisada em 28/12/2026 |
| [0019](0019-identificador-ed25519-no-jwt.md) | Identificador `Ed25519` no cabeçalho do JWT | Aceita |
| [0009](0009-download-por-link-temporario.md) | Download por link temporário | Aceita, revisada em 28/12/2026 |
| [0016](0016-controles-de-seguranca.md) | Controles de segurança da aplicação | Aceita, revisada em 28/12/2026 |
| [0020](0020-recuperacao-de-senha-por-link.md) | Recuperação de senha por link no e-mail | Aceita |

## Página

| ADR | Decisão | Status |
|---|---|---|
| [0002](0002-interface-web-sem-frameworks.md) | Interface web em HTML, CSS e JavaScript puros | Aceita, revisada em 23/12/2026 |
| [0011](0011-atualizacao-da-lista-por-polling.md) | Atualização da lista por polling | Aceita, revisada em 28/12/2026 |

## Qualidade e observabilidade

| ADR | Decisão | Status |
|---|---|---|
| [0014](0014-lint-com-golangci-lint.md) | Lint com golangci-lint | Aceita |
| [0021](0021-metricas-com-prometheus-e-grafana.md) | Métricas com Prometheus e Grafana | Aceita |
| [0022](0022-rastreamento-com-opentelemetry-e-jaeger.md) | Rastreamento entre os serviços com OpenTelemetry e Jaeger | Aceita |

## Como uma decisão muda

Se uma decisão aceita mudar, um novo ADR a substitui, e o antigo passa a ter o status "substituída por ADR nnnn". Um ajuste que mantém a decisão pode ser feito no próprio ADR, com a data e o motivo da revisão no status.

---

<kbd>[⬅ Voltar ao README](../../README.md)</kbd>
