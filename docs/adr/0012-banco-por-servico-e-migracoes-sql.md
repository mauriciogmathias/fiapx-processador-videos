<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0012 — Banco por serviço e migrações em SQL puro

- **Status:** aceita em 14/12/2026
- **Atende:** RT01, RC02, entregável "script de criação do banco"

## Contexto

Microsserviços não devem compartilhar tabelas. O PDF pede o script de criação do banco como entregável, e o esquema vai mudar durante o desenvolvimento.

## Decisão

- Um PostgreSQL com **um schema por serviço** e **um usuário de banco por serviço**, com permissão só no próprio schema.
- **Migrações em SQL puro**, em `backend/servicos/<servico>/migracoes/`, numeradas e só para a frente, aplicadas pelo próprio serviço na inicialização por uma rotina em Go com tabela de controle.
- A rotina usa um **advisory lock** do PostgreSQL, para que várias réplicas iniciando juntas não apliquem a mesma migração.

## Alternativas consideradas

- **Ferramenta externa (golang-migrate, goose):** mais uma dependência para um problema pequeno.
- **Scripts de inicialização do container do PostgreSQL:** só rodam com o banco vazio e não acompanham as mudanças.
- **Um PostgreSQL por serviço:** isolamento maior, mas três bancos para operar num ambiente local.

## Consequências

- A regra "serviços não acessam o banco uns dos outros" passa a ser garantida pelo banco, não só por convenção.
- Os arquivos SQL formam o entregável do script de criação do banco.
- Uma migração já integrada à `develop` nunca é alterada: mudanças viram uma nova migração.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
