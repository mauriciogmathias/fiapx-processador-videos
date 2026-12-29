<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0023 — Escala automática do processador com KEDA

- **Status:** aceita em 23/12/2026
- **Atende:** RF04, RF05, RT02, RL11

## Contexto

O processador é a parte pesada do sistema: cada réplica trata um vídeo por vez, e o ffmpeg ocupa a CPU que ela tiver. Quando chegam vários vídeos, a espera na fila só diminui com mais réplicas. No compose isso é manual (`--scale`); no Kubernetes precisa ser automático.

## Decisão

**KEDA 2.21.2**, que lê o tamanho da fila `processador.videos-enviados` e ajusta as réplicas pelo HPA do próprio Kubernetes.

- **Uma réplica por vídeo** na fila ou em processamento, de 1 a 3. A mínima fica no ar para o primeiro vídeo não esperar um pod subir. A máxima cabe numa máquina de desenvolvimento, com até 2 CPUs por réplica; num cluster maior, basta mudar o `maxReplicaCount`.
- **A leitura é pela API de gestão do RabbitMQ:** pelo AMQP, o KEDA não contaria os vídeos já entregues ao processador, e a escala cairia no meio do trabalho.
- **Reduzir não interrompe nenhum vídeo.** O Kubernetes pode escolher uma réplica ocupada, então ela tem 10 minutos para terminar (`terminationGracePeriodSeconds`), mais que o limite de 9 minutos por vídeo. Se mesmo assim ela cair, a mensagem volta para a fila ([ADR 0018](0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md)).
- **As réplicas a mais saem depois de 1 minuto** sem fila, e não dos 5 minutos do padrão, que existem para proteger serviços em que reduzir custa caro.

## Alternativas consideradas

- **HPA pela CPU:** a CPU fica em 100% com um vídeo ou com cinquenta, então não mostra o tamanho da fila; a escala sobe aos poucos e cria réplica à toa com um vídeo só. No kind também exige instalar um componente, o `metrics-server`.
- **HPA com a métrica da fila vinda do Prometheus:** exige um adaptador e mais configuração para chegar ao mesmo resultado do KEDA.
- **Um Job por vídeo** (`ScaledJob` do KEDA): cada vídeo pagaria a subida de um pod, e o processador teria de mudar para sair depois de um vídeo.

## Consequências

- Três componentes a mais no cluster, que reservam 0,3 CPU e 300 MB.
- Se o KEDA ou a API de gestão pararem, as réplicas ficam como estão e os vídeos seguem sendo processados.
- A versão do Kubernetes precisa ficar na faixa testada pelo KEDA: a 2.21 vai da 1.34 à 1.36.
- Medido em 23/12/2026 com o `infra/testes/verificar_escala.sh`: com 6 vídeos de 3 min enviados juntos, o processador foi de 1 direto para 3 réplicas entre 11 e 26 s, e voltou a 1 cerca de 1 min depois do último vídeo. Uma réplica desligada no meio de um vídeo de 434 MB terminou o trabalho na primeira tentativa.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
