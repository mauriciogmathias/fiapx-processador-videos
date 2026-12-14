# ADR 0015 — Docker Compose e Kubernetes local com kind

- **Status:** aceita em 14/12/2026
- **Atende:** RT02, RT05, stack recomendada (p. 3)

## Contexto

O PDF recomenda "Docker + Kubernetes ou Docker Compose" e pede um vídeo mostrando o projeto funcionando, sem exigir a aplicação no ar. O grupo tem 5 pessoas e quer demonstrar a escala do processamento.

## Decisão

- **Docker Compose** para o desenvolvimento: cada integrante sobe o sistema inteiro com um comando.
- **Kubernetes local com kind** para a demonstração e a entrega, com escala automática do processador (mecanismo em DP08).
- **Sem nuvem.** As imagens são publicadas no GitHub Container Registry, para `linux/amd64` e `linux/arm64`.

## Alternativas consideradas

- **Só Docker Compose:** mais simples, mas não demonstra escala automática.
- **Nuvem pública:** custo, contas e risco de a demonstração depender de serviço externo.

## Consequências

- Custo zero, e o avaliador reproduz tudo localmente.
- Duas formas de executar para manter em sincronia: o Compose e os manifestos do Kubernetes.
- O ingress-nginx não é usado ([ADR 0008](0008-nginx-como-proxy-reverso.md)).
