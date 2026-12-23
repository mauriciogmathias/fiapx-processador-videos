-- Uma linha por video notificado: a chave primaria impede o segundo e-mail do mesmo video (ADR
-- 0004). Sem dados pessoais: o e-mail do dono so passa pelo pedido.
CREATE TABLE notificacoes_enviadas (
    id_video uuid PRIMARY KEY,
    enviada_em timestamptz NOT NULL
);
