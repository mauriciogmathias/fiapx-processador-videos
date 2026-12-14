# FIAP X — Processador de Vídeos

Sistema de processamento de vídeos desenvolvido para o Hackathon da Fase 5 da pós-graduação POSTECH SOAT, da FIAP.

O usuário se cadastra, envia um ou mais vídeos e recebe, para cada um, um arquivo `.zip` com os frames extraídos (1 frame por segundo, em PNG). O sistema mostra o status de cada vídeo, avisa o usuário por e-mail em caso de erro e foi desenhado para processar vários vídeos ao mesmo tempo, escalar horizontalmente e não perder pedidos em picos de uso.

Este projeto é a evolução de um protótipo monolítico, reconstruído com microsserviços, mensageria, persistência, testes automatizados e CI/CD.

## Arquitetura

- **Microsserviços em Go:** autenticação, vídeos, processador e notificação, cada um organizado em Clean Architecture.
- **Mensageria:** RabbitMQ 4.4 com o protocolo AMQP 1.0, desacoplando o recebimento do processamento.
- **Dados:** PostgreSQL (persistência), Redis (cache) e SeaweedFS (armazenamento de objetos compatível com S3, para os vídeos e os arquivos `.zip`).
- **Interface:** página web em HTML, CSS e JavaScript.
- **Infraestrutura:** Docker Compose para desenvolvimento e Kubernetes (kind) para demonstração da escala automática.
- **Monitoramento:** Prometheus e Grafana.
- **CI/CD:** GitHub Actions.

A análise completa dos requisitos, as decisões de projeto e o plano de trabalho estão em [docs/ANALISE_PROJETO.md](docs/ANALISE_PROJETO.md).

## Como executar

> Em construção. Esta seção será completada conforme os serviços forem implementados.

### Pré-requisitos

- Docker (com Docker Compose)
- Go 1.27 ou superior, para desenvolver e rodar os testes localmente

## Documentação

- [Análise do projeto](docs/ANALISE_PROJETO.md)
- [Arquitetura](docs/arquitetura/README.md): diagramas C4 e de sequência
- [Decisões de arquitetura (ADRs)](docs/adr/README.md)
- [Contratos](docs/contratos/README.md): rotas (OpenAPI), eventos e modelo de dados
