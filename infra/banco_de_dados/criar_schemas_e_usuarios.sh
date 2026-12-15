#!/bin/sh
# Roda uma unica vez, na primeira subida do PostgreSQL (volume vazio), pelo mecanismo
# /docker-entrypoint-initdb.d da imagem oficial. Cria um schema e um usuario de banco por
# servico, com permissao so no proprio schema (ADR 0012). As tabelas sao criadas depois
# pelas migracoes de cada servico.
set -eu

revogar_acesso_publico() {
    psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
        -v banco="$POSTGRES_DB" <<'SQL'
REVOKE ALL ON DATABASE :"banco" FROM PUBLIC;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
SQL
}

criar_schema_e_usuario() {
    nome_schema="$1"
    senha_usuario="$2"
    psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
        -v banco="$POSTGRES_DB" \
        -v schema="$nome_schema" \
        -v usuario="usuario_$nome_schema" \
        -v senha="$senha_usuario" <<'SQL'
CREATE ROLE :"usuario" LOGIN PASSWORD :'senha';
GRANT CONNECT ON DATABASE :"banco" TO :"usuario";
CREATE SCHEMA :"schema" AUTHORIZATION :"usuario";
ALTER ROLE :"usuario" SET search_path = :"schema";
SQL
}

revogar_acesso_publico
criar_schema_e_usuario autenticacao "$SENHA_BANCO_AUTENTICACAO"
criar_schema_e_usuario videos "$SENHA_BANCO_VIDEOS"
criar_schema_e_usuario notificacao "$SENHA_BANCO_NOTIFICACAO"
