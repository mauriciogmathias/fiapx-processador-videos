<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0022 — Rastreamento entre os serviços com OpenTelemetry e Jaeger

- **Status:** aceita em 23/12/2026
- **Atende:** RL21; ajuda a acompanhar RF04 (vários vídeos ao mesmo tempo), RF05 (não perder pedidos) e RF08 (aviso de erro)

## Contexto

Um vídeo passa por três serviços e quatro mensagens entre o envio e o e-mail. As métricas ([ADR 0021](0021-metricas-com-prometheus-e-grafana.md)) mostram que algo está lento ou falhando, mas não em qual vídeo nem em qual etapa, e os logs de cada serviço ficam separados.

## Decisão

- Cada vídeo tem **um rastro**, com o tempo de cada etapa: envio, gravação, fila, ffprobe, ffmpeg, zip, status e e-mail. O pedido de senha nova também tem o seu.
- Os serviços usam a biblioteca oficial do **OpenTelemetry**, isolada no pacote `compartilhado/rastreamento`. Só os adaptadores abrem trechos: o domínio e os casos de uso não conhecem o rastreamento.
- O **Jaeger** recebe os trechos por OTLP e mostra a linha do tempo. Guarda em memória os 5000 rastros mais novos.
- O rastro atravessa a fila na propriedade `traceparent` da mensagem, no formato do W3C Trace Context. Como a outbox publica depois, em segundo plano, o serviço de vídeos guarda esse valor com o evento (coluna `contexto_rastro`).
- Os trechos são enviados em segundo plano. **Com o Jaeger fora do ar, só o rastro se perde:** o serviço segue, com um aviso no log, e o encerramento espera no máximo 2 segundos pelo último envio.
- As linhas de log de um trabalho rastreado levam o `idRastro`, que liga o log ao rastro. Poucas ficam sem ele, como a falha ao apagar a pasta de trabalho.
- Os trechos levam só identificadores e resultados, nunca nome, e-mail, nome de arquivo nem token. O trecho que falhou fica marcado sem a mensagem do erro, que pode conter esses dados e está no log.
- As consultas (`GET`) não abrem rastro. A página repete a listagem a cada 5 segundos, e isso tiraria da memória do Jaeger os rastros dos vídeos. A duração delas já está nas métricas.
- Um `traceparent` vindo do navegador é ignorado: a API é a entrada pública do sistema.

## Alternativas consideradas

- **Só o identificador nos logs, escrito à mão:** sem dependência, mas sem a linha do tempo, que é o objetivo.
- **Escrever o protocolo à mão, como nas métricas:** o envio em lote, as novas tentativas e o descarte sob carga são bem mais complexos que o formato de texto do Prometheus.
- **Grafana Tempo:** mostraria os rastros no Grafana, mas pede armazenamento próprio e mais configuração. Como os serviços falam OTLP, trocar o Jaeger por ele muda só o endereço de envio.
- **Instrumentação automática de HTTP e banco:** mais dependências e trechos que não ajudam a entender o caminho do vídeo.

## Consequências

- Quatro módulos diretos novos, todos do OpenTelemetry, e os que eles trazem.
- Todos os vídeos são rastreados. Com um volume muito maior, seria preciso rastrear só uma parte deles.
- Uma nova tentativa aparece no mesmo rastro, ao lado da anterior.
- Na primeira tentativa há sempre um download com `encontrado=false`: é o processador conferindo se o zip já existe.
- Um trecho vermelho diz que a etapa não terminou, não de quem foi o erro. Um vídeo acima do limite, por exemplo, interrompe a gravação e a deixa vermelha, mas o `POST` mostra o status `413`.
- Com o RabbitMQ fora do ar, cada nova tentativa de publicar, uma por segundo, aparece no rastro do vídeo. O rastro fica longo, mas o vídeo segue quando a fila volta.
- **Limitação aceita:** recriar o container do Jaeger apaga os rastros, e a documentação dele não recomenda a memória para produção. Em produção, ele precisa de um banco próprio.
- **Limitação aceita:** o Jaeger não pede senha. A porta dele só atende esta máquina, e os rastros não têm dados pessoais.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
