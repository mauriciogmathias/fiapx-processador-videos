-- Pedido de senha nova em aberto (RL20). Uma linha por usuario: pedir de novo substitui o link
-- anterior. Guarda so o hash do codigo; o codigo so existe no link enviado por e-mail.
CREATE TABLE recuperacoes_senha (
    id_usuario uuid PRIMARY KEY REFERENCES usuarios (id),
    hash_codigo text NOT NULL,
    criada_em timestamptz NOT NULL,
    expira_em timestamptz NOT NULL,
    CONSTRAINT recuperacoes_senha_hash_codigo_unico UNIQUE (hash_codigo)
);
