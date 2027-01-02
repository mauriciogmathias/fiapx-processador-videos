-- Codigo que a pagina da a cada envio: repetir o envio depois de uma queda nao cria um segundo video
-- (ADR 0003). Vazio nos videos anteriores e nos envios sem o codigo.

-- Pelo mesmo motivo da migracao 0002: melhor falhar e tentar de novo que segurar os envios
SET LOCAL lock_timeout = '5s';

ALTER TABLE videos ADD COLUMN codigo_envio uuid;

-- Por usuario: o codigo vem de fora, e o de uma pessoa nunca pode levar ao video de outra
CREATE UNIQUE INDEX videos_codigo_envio ON videos (id_usuario, codigo_envio);
