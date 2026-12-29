<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0015 — Docker Compose e Kubernetes local com kind

- **Status:** aceita em 14/12/2026; revisada em 23/12/2026, com o fluxo de publicação das imagens e os manifestos do Kubernetes
- **Atende:** RT02, RT05, stack recomendada (p. 3)

## Contexto

O PDF recomenda "Docker + Kubernetes ou Docker Compose" e pede um vídeo mostrando o projeto funcionando, sem exigir a aplicação no ar. O grupo tem 5 pessoas e quer demonstrar a escala do processamento.

## Decisão

- **Docker Compose** para o desenvolvimento: cada integrante sobe o sistema inteiro com um comando.
- **Kubernetes local com kind** para a demonstração e a entrega, com escala automática do processador ([ADR 0023](0023-escala-automatica-com-keda.md)). O `infra/subir_kubernetes.sh` cria o cluster, constrói as imagens e aplica os manifestos de `infra/kubernetes/`.
- **Sem nuvem.** As imagens são publicadas no GitHub Container Registry, para `linux/amd64` e `linux/arm64`.
- **Publicação só a partir da `main`:** cada merge nela roda todas as verificações, e as imagens só são publicadas se todas passarem. Cada uma recebe a tag do commit (`sha-<commit>`) e a `latest`. Uma publicação antiga não deve ser reexecutada: a `latest` voltaria para o commit antigo. O Go compila direto para as duas arquiteturas; só os comandos do Alpine usam emulação.

## Alternativas consideradas

- **Só Docker Compose:** mais simples, mas não demonstra escala automática.
- **Nuvem pública:** custo, contas e risco de a demonstração depender de serviço externo.

## Consequências

- Custo zero, e o avaliador reproduz tudo localmente.
- Duas formas de executar para manter em sincronia: o Compose e os manifestos do Kubernetes. Os arquivos de banco, fila e monitoramento são os mesmos nos dois; só a definição dos containers se repete. O CI sobe as duas a cada mudança no código, na página ou na infraestrutura e, no cluster, confere também a escala automática.
- O ingress-nginx não é usado ([ADR 0008](0008-nginx-como-proxy-reverso.md)).

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
