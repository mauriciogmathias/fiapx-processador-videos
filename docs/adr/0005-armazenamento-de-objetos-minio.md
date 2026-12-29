<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0005 — MinIO para vídeos e zips

- **Status:** substituída pelo [ADR 0017](0017-armazenamento-de-objetos-seaweedfs.md) em 14/12/2026 (o MinIO foi descontinuado)
- **Atende:** RT01, RT02

## Contexto

O projeto base grava vídeos e zips no disco local do servidor. Com várias réplicas do serviço de vídeos e do processador, o arquivo gravado por uma réplica precisa ser lido por outra.

## Decisão

Armazenamento de objetos com o **MinIO**, compatível com S3, em container e com volume persistente. O serviço de vídeos grava o vídeo em streaming no envio; o processador lê o vídeo e grava o zip; o download é transmitido em streaming pelo serviço de vídeos.

## Alternativas consideradas

- **Volume compartilhado entre réplicas:** no Kubernetes exige um volume com escrita simultânea por vários nós, que o kind não oferece de forma simples.
- **Guardar os arquivos no PostgreSQL:** inadequado para arquivos de centenas de MB.

## Consequências

- As réplicas não dependem do disco umas das outras.
- O cliente do MinIO é uma dependência externa, a propor na etapa de implementação (a assinatura SigV4 é arriscada de fazer à mão).
- Na nuvem, o MinIO poderia ser trocado por um S3 sem mudar o código dos serviços.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
