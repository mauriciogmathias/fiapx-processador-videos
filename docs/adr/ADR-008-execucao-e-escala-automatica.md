<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# ADR-008 — Execução local e escala automática com KEDA

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 14/12/2026; escala em 23/12/2026 |
| **Atende** | RF04, RF05, RT02, RT05, RL11 |
| **Relacionados** | [RFC-002 — Mensageria](../rfc/RFC-002-mensageria-sem-perda-de-pedidos.md) |
| **Reúne** | ADRs 0015 e 0023 da numeração antiga |

## Contexto

O enunciado recomenda "Docker + Kubernetes ou Docker Compose" e pede um vídeo do projeto funcionando, sem exigir a aplicação no ar.

O processador é a parte pesada: cada réplica trata um vídeo por vez, e o ffmpeg ocupa a CPU que ela tiver. Quando chegam vários vídeos, a espera só diminui com mais réplicas.

## Decisão

**Onde roda**

- **Docker Compose** para o desenvolvimento: o sistema inteiro sobe com um comando.
- **Kubernetes local, com kind,** para a escala automática. Um script cria o cluster e aplica os manifestos.
- **Sem nuvem.** As imagens são publicadas no GitHub Container Registry, para Linux x64 e arm64, só a partir da `main` e só se todas as verificações passarem.

**Como escala**

- O **KEDA** lê o tamanho da fila e ajusta as réplicas do processador: uma por vídeo na fila ou em processamento, **de 1 a 3**. A mínima evita esperar um container subir. A máxima cabe numa máquina de desenvolvimento, e num cluster maior basta mudar um número.
- A leitura é pela API de gestão do RabbitMQ. Pelo AMQP, o KEDA não contaria os vídeos já entregues, e a escala cairia no meio do trabalho.
- **Reduzir não interrompe nenhum vídeo:** a réplica tem 10 minutos para terminar, mais que o limite de 9 por vídeo.
- As réplicas a mais saem depois de 1 minuto sem fila.

## Alternativas consideradas

1. **Só Docker Compose:** mais simples, mas sem escala automática.
2. **Nuvem pública:** custo, contas e o risco de a demonstração depender de um serviço externo.
3. **HPA pela CPU:** ela fica em 100% com um vídeo ou com cinquenta, então não mostra o tamanho da fila.
4. **HPA com a métrica vinda do Prometheus:** exige um adaptador para chegar ao mesmo resultado.
5. **Um Job por vídeo:** cada vídeo pagaria a subida de um container.

## Consequências

### Positivas

- Custo zero, e o avaliador reproduz tudo localmente.
- A escala é provada por um script, que roda no CI num cluster criado do zero. Os tempos medidos estão no [README](../../README.md#escala-automática).
- Se o KEDA parar, as réplicas ficam como estão, e os vídeos seguem.

### Negativas

- São duas formas de executar para manter em sincronia. Os arquivos de banco, fila e monitoramento são os mesmos; só a definição dos containers se repete.
- O KEDA acrescenta três componentes ao cluster, que reservam 0,3 CPU e 300 MB.
- A versão do Kubernetes precisa ficar na faixa testada pelo KEDA: a 2.21 vai da 1.34 à 1.36.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
