-- Videos enviados e a outbox dos eventos (docs/contratos/modelo-de-dados.md). A maquina de
-- estados fica no dominio; o banco so garante valores validos.
CREATE TABLE videos (
    id uuid PRIMARY KEY,
    id_usuario uuid NOT NULL,
    nome_usuario text NOT NULL,
    email_usuario text NOT NULL,
    nome_arquivo text NOT NULL,
    tamanho_bytes bigint NOT NULL CONSTRAINT videos_tamanho_positivo CHECK (tamanho_bytes > 0),
    chave_objeto_video text NOT NULL,
    chave_objeto_zip text,
    status text NOT NULL CONSTRAINT videos_status_valido CHECK (status IN ('RECEBIDO', 'PROCESSANDO', 'CONCLUIDO', 'ERRO')),
    quantidade_frames integer,
    codigo_motivo_erro text,
    recebido_em timestamptz NOT NULL,
    atualizado_em timestamptz NOT NULL,
    finalizado_em timestamptz,
    video_original_apagado_em timestamptz,
    arquivos_expirados_em timestamptz
);

CREATE INDEX videos_listagem_usuario ON videos (id_usuario, recebido_em DESC);

CREATE INDEX videos_retencao_pendente ON videos (finalizado_em) WHERE arquivos_expirados_em IS NULL;

CREATE TABLE outbox (
    id uuid PRIMARY KEY,
    chave_roteamento text NOT NULL,
    conteudo jsonb NOT NULL,
    criado_em timestamptz NOT NULL DEFAULT now(),
    publicado_em timestamptz
);

CREATE INDEX outbox_pendentes ON outbox (criado_em, id) WHERE publicado_em IS NULL;
