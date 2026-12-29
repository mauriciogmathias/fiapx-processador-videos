<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0017 — Armazenamento de objetos com SeaweedFS

- **Status:** aceita em 14/12/2026
- **Atende:** RT01, RT02
- **Substitui:** [ADR 0005](0005-armazenamento-de-objetos-minio.md)

## Contexto

O ADR 0005 escolheu o MinIO para guardar vídeos e zips. Na revisão das fontes oficiais, em 14/12/2026, verificamos que o repositório do MinIO foi **arquivado** e não é mais mantido: a edição gratuita passou a ser distribuída só como código-fonte, a última versão é de outubro de 2025, e a imagem `minio/minio` não está mais disponível no Docker Hub. Um componente sem correções de segurança não deve entrar num projeto novo.

A necessidade continua a mesma: um armazenamento compatível com S3, compartilhado entre as réplicas, rodando em container.

## Decisão

**SeaweedFS** (Apache 2.0) com a API S3, em container e com volume persistente. Ele é o mais maduro e usado entre as alternativas ativas, e tem imagens para amd64 e arm64.

Os serviços acessam o armazenamento só pela API S3, atrás de uma interface dos casos de uso, com o cliente `minio-go` (Apache 2.0, mantido, compatível com qualquer servidor S3). Nos documentos, o componente é chamado de "armazenamento de objetos" ou "armazenamento S3".

**Validação (14/12/2026, SeaweedFS 4.57 e `minio-go` v7.4.1, em arm64):** envio de 500 MB em streaming, com e sem tamanho conhecido, em partes de 16 MB e com no máximo 33 MB de memória no cliente; download em streaming com o mesmo SHA-256 do envio; listagem por prefixo com data de modificação (usada na limpeza de órfãos); remoção, `NoSuchKey` para objeto removido e recusa de credencial errada. Tudo passou. Se algum ponto falhar mais adiante, a alternativa é o RustFS.

## Alternativas consideradas

- **Manter o MinIO numa versão antiga:** sem correções de segurança.
- **RustFS** (Apache 2.0): feito para substituir o MinIO, mas é o mais jovem (1.0 em 2026). Fica como alternativa.
- **Garage** (AGPL 3.0): muito leve, mas exige passos de configuração por linha de comando na primeira subida.
- **AIStor Free:** sucessor comercial do MinIO, com licença proprietária.

## Consequências

- Como o acesso é só pela API S3, trocar o servidor não muda o código dos serviços.
- O ADR 0005 fica como registro da escolha anterior. Os outros já citam só o armazenamento de objetos.
- No `compose.yaml`, o SeaweedFS roda no modo de nó único para desenvolvimento (`weed mini`), que cria o bucket na subida. A credencial vem de variáveis de ambiente e, por estar definida desde a subida, a API S3 nunca fica aberta sem autenticação.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
