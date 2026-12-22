-- A tabela passa a servir tambem para o e-mail de senha nova (RL20), que nao tem video: a chave e o
-- identificador do video ou o do pedido de senha.
ALTER TABLE notificacoes_enviadas RENAME COLUMN id_video TO id_notificacao;
