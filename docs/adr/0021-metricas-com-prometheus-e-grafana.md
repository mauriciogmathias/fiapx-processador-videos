<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0021 — Métricas com Prometheus e Grafana

- **Status:** aceita em 23/12/2026
- **Atende:** RL12; ajuda a acompanhar RF04 (vários vídeos ao mesmo tempo), RF05 (não perder pedidos) e RF08 (aviso de erro)

## Contexto

O enunciado sugere o monitoramento com Prometheus e Grafana. Sem ele, só os logs mostram se a fila está crescendo, se os vídeos estão falhando ou se os e-mails estão saindo, e não há como demonstrar o efeito de ter mais processadores.

## Decisão

- Cada serviço entrega `GET /metricas` na rede interna. O Prometheus coleta a cada 10 segundos, e o Grafana mostra um painel único. A configuração dos dois fica em `infra/monitoramento/`.
- O formato de texto do Prometheus é escrito à mão no pacote `compartilhado/metricas`, sem dependência nova: são contadores, medidores e histogramas, em cerca de 250 linhas testadas.
- A quantidade de vídeos por status e de eventos pendentes é lida do banco a cada coleta. Contadores em memória voltariam a zero a cada reinício e não mostrariam a situação real.
- O tamanho das filas vem do próprio RabbitMQ, pela rota que separa uma fila da outra (`/metrics/detailed`).
- O Prometheus encontra as réplicas pelo DNS do compose, então `--scale processador=3` aparece no painel sem mudar a configuração.
- Uma réplica que some deixa de contar em até 30 segundos (`--query.lookback-delta`). O padrão, de 5 minutos, mostraria réplicas inexistentes sempre que o Prometheus reiniciasse junto com os serviços, e isso levaria a decisões erradas de escala. O valor precisa ser maior que o intervalo de coleta. Uma coleta que falha abre um buraco no gráfico até a seguinte, com qualquer valor.
- O processador, que não tinha rota nenhuma, passa a responder também `GET /saude`: está saudável enquanto a conexão com o RabbitMQ estiver aberta.
- O painel muda só pelo repositório. As duas portas atendem apenas a própria máquina, e o Grafana pede senha.

## Alternativas consideradas

- **Biblioteca oficial `client_golang`:** cobre muito mais do que o projeto usa e traria módulos novos para todos os serviços. Vale a troca se forem necessários recursos como histogramas nativos.
- **Exportadores separados para PostgreSQL, Redis e nginx:** um container a mais para cada um, com números que o painel não precisa.
- **ELK:** centraliza logs, não métricas, e pede bem mais memória do que o resto do sistema junto.

## Consequências

- Uma falha do Prometheus ou do Grafana não afeta os serviços: são eles que são consultados.
- O histórico fica 15 dias, o padrão do Prometheus.
- Os contadores em memória recomeçam do zero quando o serviço reinicia. As consultas com `rate` e `increase` já levam isso em conta.
- Não há alertas automáticos: o painel precisa ser olhado.
- **Limitação aceita:** o Prometheus não pede senha. A porta dele só atende esta máquina, e as métricas não têm dados pessoais.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
