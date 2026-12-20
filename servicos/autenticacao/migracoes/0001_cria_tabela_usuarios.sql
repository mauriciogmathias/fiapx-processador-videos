-- Usuarios do cadastro (RL01). O nome de usuario e unico como foi digitado (sempre em
-- minusculas); o e-mail e unico sem diferenciar maiusculas de minusculas.
CREATE TABLE usuarios (
    id uuid PRIMARY KEY,
    nome_usuario text NOT NULL,
    email text NOT NULL,
    hash_senha text NOT NULL,
    criado_em timestamptz NOT NULL,
    CONSTRAINT usuarios_nome_usuario_unico UNIQUE (nome_usuario)
);

CREATE UNIQUE INDEX usuarios_email_unico ON usuarios (lower(email));
