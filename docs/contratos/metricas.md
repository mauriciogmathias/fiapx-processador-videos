# Métricas

Cada serviço entrega as suas métricas em `GET /metricas`, no formato de texto 0.0.4 do Prometheus, só na rede interna ([ADR 0021](../adr/0021-metricas-com-prometheus-e-grafana.md)). O Prometheus coleta a cada 10 segundos, e o painel do Grafana (`infra/monitoramento/grafana/paineis/visao-geral.json`) usa estes nomes: mudar um deles exige mudar o painel no mesmo PR.

| Métrica | Tipo | Serviço | Rótulos | Mostra |
|---|---|---|---|---|
| `fiapx_videos` | medidor | vídeos | `status`: os quatro status do vídeo | Vídeos guardados em cada status, lidos do banco |
| `fiapx_eventos_pendentes` | medidor | vídeos | nenhum | Eventos da outbox que o RabbitMQ ainda não aceitou (RF05) |
| `fiapx_processamento_duracao_segundos` | histograma | processador | `resultado`: `concluido`, `recusado`, `sem_original` ou `falha_temporaria` | Duração e quantidade de tentativas de processar um vídeo |
| `fiapx_processamentos_em_andamento` | medidor | processador | nenhum | Vídeos em processamento agora |
| `fiapx_notificacoes_total` | contador | notificação | `tipo`: `notificacao.solicitada` ou `senha-nova.solicitada`; `resultado`: `enviada`, `repetida`, `invalida` ou `falha_temporaria` | Pedidos de e-mail tratados (RF08) |
| `fiapx_http_requisicao_duracao_segundos` | histograma | autenticação e vídeos | `rota`: padrão da rota, como `GET /api/videos/{idVideo}`; `status`: código HTTP | Duração e quantidade de requisições. Cada combinação só aparece depois da primeira ocorrência |
| `fiapx_http_respostas_total` | contador | autenticação e vídeos | `classe`: `2xx`, `3xx`, `4xx` ou `5xx` | Respostas por tipo. Começa em zero, então mostra até a primeira falha |

- **Vídeos e eventos pendentes** vêm do banco, então todas as réplicas mostram os mesmos números. Nas consultas, use `max`, e não `sum`. Com o banco fora do ar, elas somem da coleta e as outras continuam.
- **Rótulos** têm sempre um conjunto pequeno de valores. Identificador de vídeo, nome de usuário, e-mail e nome de arquivo nunca aparecem em uma métrica.
- **Rota `nao identificada`:** pedidos recusados antes de chegar a uma rota, como os sem token válido. Uma rota que não existe aparece como `/`.
- **Filas:** o próprio RabbitMQ informa o tamanho e os consumidores de cada uma, como `rabbitmq_detailed_queue_messages{queue="processador.videos-enviados"}`.
