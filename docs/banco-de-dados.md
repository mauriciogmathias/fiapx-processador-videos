<kbd>[⬅ Voltar ao README](../README.md)</kbd>

[Requisitos](requisitos.md) · [Arquitetura](arquitetura.md) · [Fluxos](fluxos.md) · [API](api.md) · [Eventos](eventos.md) · **Banco de dados** · [Decisões](adr/README.md)

# Banco de dados

Tabelas de cada serviço, chaves do cache e organização dos arquivos no armazenamento de objetos. Decisões em [ADR 0012](adr/0012-banco-por-servico-e-migracoes-sql.md), [ADR 0013](adr/0013-retencao-por-rotina-periodica.md) e [ADR 0017](adr/0017-armazenamento-de-objetos-seaweedfs.md). As tabelas são criadas pelas migrações em SQL de cada serviço, que formam o entregável "script de criação do banco" (PDF, p. 4).

- [Organização do PostgreSQL](#organização-do-postgresql)
- [Schema `autenticacao`](#schema-autenticacao)
- [Schema `videos`](#schema-videos)
- [Schema `notificacao`](#schema-notificacao)
- [Cache no Redis](#cache-no-redis)
- [Arquivos no armazenamento de objetos](#arquivos-no-armazenamento-de-objetos)

## Organização do PostgreSQL

| Schema | Usuário de banco | Dono |
|---|---|---|
| `autenticacao` | `usuario_autenticacao` | Serviço de autenticação |
| `videos` | `usuario_videos` | Serviço de vídeos |
| `notificacao` | `usuario_notificacao` | Serviço de notificação |

Cada usuário de banco só tem permissão no próprio schema. Os schemas e os usuários são criados por [`infra/banco_de_dados/criar_schemas_e_usuarios.sh`](../infra/banco_de_dados/criar_schemas_e_usuarios.sh) na primeira subida do PostgreSQL; as tabelas, pelas migrações de cada serviço. O processador não tem banco. Não há chave estrangeira entre schemas: o `id_usuario` guardado pelo serviço de vídeos é uma referência lógica, vinda do token.

Cada schema tem a sua tabela de controle das migrações, `migracoes_aplicadas` (`versao` inteiro como chave, `nome` e `aplicada_em`).

Todas as datas são `timestamptz`, em UTC.

## Schema `autenticacao`

```mermaid
erDiagram
    usuarios {
        uuid id PK "UUID v7"
        text nome_usuario UK "minusculas, 3 a 30 caracteres"
        text email UK "unico sem diferenciar maiusculas"
        text hash_senha "algoritmo, iteracoes, salt e hash"
        timestamptz criado_em
    }
    recuperacoes_senha {
        uuid id_usuario PK, FK "um pedido em aberto por usuario"
        text hash_codigo UK "SHA-256 do codigo do link"
        timestamptz criada_em
        timestamptz expira_em
    }
    usuarios ||--o| recuperacoes_senha : "pede"
```

| Coluna de `usuarios` | Regra |
|---|---|
| `nome_usuario` | Único |
| `email` | Único por `lower(email)` |
| `hash_senha` | Texto no formato `pbkdf2-sha256$600000$<salt em base64>$<hash em base64>`, para permitir trocar os parâmetros no futuro ([ADR 0006](adr/0006-hash-de-senha-pbkdf2.md)) |

A tabela `recuperacoes_senha` guarda no máximo um pedido por usuário (RL20): pedir de novo substitui o link anterior, e usar o link apaga a linha no mesmo comando que troca a senha. O código em si nunca é gravado, só o hash ([ADR 0020](adr/0020-recuperacao-de-senha-por-link.md)).

## Schema `videos`

```mermaid
erDiagram
    videos {
        uuid id PK "UUID v7"
        uuid id_usuario "referencia logica, vinda do token"
        uuid codigo_envio "da pagina, unico por usuario; opcional"
        text nome_usuario "para a notificacao"
        text email_usuario "para a notificacao"
        text nome_arquivo "so para exibicao"
        bigint tamanho_bytes
        text chave_objeto_video
        text chave_objeto_zip "preenchida em CONCLUIDO"
        text status "RECEBIDO, PROCESSANDO, CONCLUIDO ou ERRO"
        integer quantidade_frames "preenchida em CONCLUIDO"
        text codigo_motivo_erro "preenchido em ERRO"
        timestamptz recebido_em
        timestamptz atualizado_em
        timestamptz finalizado_em "CONCLUIDO ou ERRO"
        timestamptz video_original_apagado_em
        timestamptz arquivos_expirados_em
    }
    outbox {
        uuid id PK "igual ao idEvento"
        text chave_roteamento
        jsonb conteudo "envelope completo"
        timestamptz criado_em
        timestamptz publicado_em "vazio enquanto pendente"
        text contexto_rastro "traceparent do W3C, opcional"
    }
```

| Item | Regra |
|---|---|
| `status` | `CHECK` com os quatro valores. A máquina de estados fica no domínio; o banco só garante valores válidos |
| `codigo_motivo_erro` | Um dos códigos de `video.falhou` ([eventos](eventos.md)). A `mensagemErro` da API é derivada dele, não é gravada |
| `disponivelAte` da API | Derivado: `finalizado_em` + prazo de retenção |
| `arquivoExpirado` da API | Derivado: `arquivos_expirados_em` preenchido |
| Índice `(id_usuario, recebido_em DESC)` | Listagem do usuário |
| Índice único `(id_usuario, codigo_envio)` | Um só vídeo quando o envio é repetido ([ADR 0003](adr/0003-mensageria-sem-perda-de-pedidos.md)). Aceita vários vídeos sem código |
| Índice parcial em `finalizado_em`, onde `arquivos_expirados_em` é nulo | Busca da limpeza periódica |
| Índice parcial em `criado_em`, onde `publicado_em` é nulo | Busca do publicador da outbox |
| `contexto_rastro` | Posição no rastro de quando o evento foi gravado, para a publicação continuar nele ([ADR 0022](adr/0022-rastreamento-com-opentelemetry-e-jaeger.md)) |
| Linhas da outbox já publicadas | Apagadas pela limpeza periódica depois do prazo de retenção, para a tabela não crescer sem limite |

O registro do vídeo e o evento da outbox são gravados na mesma transação. O publicador busca os pendentes com `FOR UPDATE SKIP LOCKED`, para várias réplicas publicarem sem disputar as mesmas linhas.

## Schema `notificacao`

```mermaid
erDiagram
    notificacoes_enviadas {
        uuid id_notificacao PK "video ou pedido de senha nova"
        timestamptz enviada_em
    }
```

A tabela guarda só o identificador da notificação (o do vídeo ou o do pedido de senha nova) e a data, sem dados pessoais: o e-mail chega no pedido de notificação e não precisa ser gravado de novo. A linha é inserida antes do envio e confirmada só depois dele, na mesma transação, para duas réplicas nunca enviarem o mesmo aviso.

## Cache no Redis

| Chave | Conteúdo | Validade |
|---|---|---|
| `videos:listagem:<idUsuario>:versao` | A versão atual da listagem do usuário, um número que começa em 0 | Sem validade; sobe a cada mudança nos vídeos do usuário (envio, status, exclusão do original, expiração) |
| `videos:listagem:<idUsuario>:<versao>` | A listagem do usuário naquela versão, em JSON | 60 segundos |

A invalidação sobe a versão em vez de apagar a chave: uma consulta que leu o banco antes da mudança grava a listagem antiga na versão velha, que ninguém mais lê. Apagar a chave deixaria essa listagem antiga valendo até o fim da validade, o que o teste ponta a ponta mostrou acontecer logo depois de um evento de status. A validade curta continua como rede de segurança: mesmo se uma invalidação falhar, a lista se corrige sozinha em até 1 minuto. Se o Redis estiver fora do ar, o serviço lê direto do PostgreSQL.

## Arquivos no armazenamento de objetos

Um bucket, `fiapx-arquivos`, com dois prefixos:

| Prefixo | Chave | Quem grava | Quem lê | Quem apaga |
|---|---|---|---|---|
| `videos/` | `videos/<idVideo><extensao>` (ex.: `videos/0193...7f30.mp4`) | Serviço de vídeos | Processador | Serviço de vídeos: na conclusão ou pela limpeza periódica |
| `zips/` | `zips/<idVideo>.zip` | Processador | Serviço de vídeos, no download | Serviço de vídeos, pela limpeza periódica |

As chaves usam sempre o identificador do vídeo, nunca o nome do arquivo enviado. Um objeto em `videos/` sem registro no banco, mais antigo que a margem de segurança, é órfão e é apagado pela limpeza periódica.

---

<kbd>[⬅ Voltar ao README](../README.md)</kbd>
