<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# RFC-003 — Escolha do banco e do armazenamento de arquivos

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 14/12/2026; revisada em 30/12/2026, com a comparação com NoSQL |
| **Atende** | RT01, RT02, RC02, entregável "script de criação do banco" |
| **Relacionados** | [RFC-002 — Mensageria](RFC-002-mensageria-sem-perda-de-pedidos.md), [ADR-005 — Download e retenção](../adr/ADR-005-download-e-retencao-dos-arquivos.md) |
| **Reúne** | ADRs 0005, 0012 e 0017 da numeração antiga |

## 1. Contexto e problema

O sistema guarda dois tipos de dado: registros pequenos, como contas e status, e arquivos grandes, de até 500 MB no envio e vários GB no zip. O protótipo gravava os arquivos no disco do servidor e não tinha banco.

Com várias réplicas, o arquivo gravado por uma precisa ser lido por outra. E microsserviços não devem compartilhar tabelas.

## 2. Decisão

### 2.1 PostgreSQL para os registros

- **Transações:** o vídeo e o evento da outbox são gravados juntos, ou nenhum dos dois. É a base da [RFC-002](RFC-002-mensageria-sem-perda-de-pedidos.md).
- **Concorrência entre réplicas:** `FOR UPDATE SKIP LOCKED` na outbox e *advisory lock* nas migrações e na limpeza.
- **Integridade:** chaves únicas impedem contas e envios repetidos, mesmo com pedidos simultâneos.

### 2.2 Um schema e um usuário por serviço

Um PostgreSQL só, em que cada serviço tem o próprio schema e um usuário com permissão só nele. É o banco, e não uma convenção, que impede um serviço de ler as tabelas de outro.

### 2.3 Migrações em SQL puro

Numeradas e só para a frente, em `backend/servicos/<servico>/migracoes/`. O próprio serviço as aplica ao iniciar, com um *advisory lock* para que réplicas iniciando juntas não repitam a mesma.

### 2.4 SeaweedFS para vídeos e zips

Armazenamento de objetos compatível com S3, em container e com volume. Os serviços usam só a API S3, atrás de uma interface, com o cliente `minio-go`.

A primeira escolha foi o MinIO. Na conferência das fontes oficiais, vimos que o repositório dele foi arquivado e que não recebe mais correções, e ele foi trocado antes de entrar no código.

**Validação em 14/12/2026:** envio de 500 MB em streaming com no máximo 33 MB de memória, download com o mesmo SHA-256, listagem, remoção e recusa de credencial errada.

As tabelas, as chaves do cache e a organização dos arquivos estão nos [contratos](../contratos.md#8-o-que-cada-serviço-guarda), e o diagrama, no [README](../../README.md#modelo-de-dados).

## 3. Alternativas consideradas

### 3.1 Banco

- **NoSQL (MongoDB, DynamoDB):** a garantia central é gravar duas coisas numa transação, com chaves únicas. É o ponto forte de um banco relacional.
- **Um PostgreSQL por serviço:** isola mais, mas são três bancos para operar num ambiente local.
- **Ferramenta de migração (golang-migrate, goose):** mais uma dependência para um problema pequeno.
- **Só os scripts de inicialização do container:** rodam apenas com o banco vazio e não acompanham as mudanças.

### 3.2 Arquivos

- **Guardar no PostgreSQL:** inadequado para arquivos de centenas de MB.
- **Volume compartilhado entre réplicas:** no Kubernetes, exige escrita simultânea por vários nós, que o kind não oferece de forma simples.
- **RustFS:** feito para substituir o MinIO, mas muito novo. É a alternativa, se o SeaweedFS falhar.
- **Garage:** leve, mas exige configuração manual na primeira subida.
- **AIStor Free:** sucessor comercial do MinIO, com licença proprietária.

## 4. Consequências

### Positivas

- As réplicas não dependem do disco umas das outras.
- Trocar o SeaweedFS por outro servidor S3 da rede interna muda só a configuração. Para um S3 na nuvem, falta ligar o TLS no cliente, que hoje usa só HTTP ([ADR-006](../adr/ADR-006-controles-de-seguranca.md)).
- Os arquivos SQL são o próprio entregável de criação do banco.

### Negativas / riscos

- O PostgreSQL é um ponto único: com ele fora do ar, login, envio e listagem param. Os vídeos já aceitos continuam guardados e seguem quando ele volta, se a queda durar até cerca de 27 minutos. Depois disso, um resultado que tenha chegado nesse meio-tempo fica na [fila de inspeção](../contratos.md#4-filas), e o vídeo precisa de ação manual.
- Uma migração integrada à `develop` nunca é alterada. Um erro vira uma nova migração.
- No ambiente local, o SeaweedFS roda no modo de nó único, sem réplica dos arquivos.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
