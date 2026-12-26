-- Posicao no rastro (W3C traceparent) de quando o evento foi gravado, para a publicacao continuar no
-- mesmo rastro (ADR 0022). Vazia nos eventos anteriores e com o rastreamento desligado.

-- Numa atualizacao gradual, a versao antiga pode estar com a outbox em uso. Esperar sem limite deixaria
-- os envios dela parados atras desta migracao: melhor falhar, e o servico tenta de novo ao reiniciar.
SET LOCAL lock_timeout = '5s';

ALTER TABLE outbox ADD COLUMN contexto_rastro text;
