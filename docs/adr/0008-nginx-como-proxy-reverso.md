# ADR 0008 — nginx como proxy reverso

- **Status:** aceita em 14/12/2026
- **Atende:** RF05, RT02, RL08, RL18 (DP05)
- **Complementada por:** [ADR 0016](0016-controles-de-seguranca.md), que torna obrigatório o limite de tentativas de login e define os cabeçalhos de segurança

## Contexto

O sistema precisa de um ponto de entrada único que sirva a página, encaminhe cada rota ao serviço certo, distribua a carga entre as réplicas e proteja os serviços com limites de tamanho e timeouts.

## Decisão

**nginx**, imagem oficial com versão fixada, configurado para:

- servir a página web e o cabeçalho `Content-Security-Policy`;
- aceitar uploads um pouco acima de 500 MB (`client_max_body_size`; o padrão é 1 MB);
- **desligar o buffering na rota de upload** (`proxy_request_buffering off`), para o arquivo seguir em streaming até o serviço;
- limitar as tentativas de login por IP (`limit_req`, desejável).

No Kubernetes, roda como um Deployment comum.

## Alternativas consideradas

- **Gateway próprio em Go:** seria um quinto serviço para escrever e testar, reimplementando o que o nginx já faz.
- **Traefik, Envoy ou Kong:** tecnologia nova para o grupo, sem ganho para os requisitos.
- **Controlador ingress-nginx no Kubernetes:** aposentado pelo projeto, sem correções desde março de 2026.

## Consequências

- Nenhum código para o gateway, só configuração.
- Sem o buffering desligado, o nginx gravaria os 500 MB em disco antes de repassar.
- Cada serviço valida o próprio token ([ADR 0007](0007-token-jwt-ed25519.md)).
- As métricas do nginx no Prometheus precisariam de um exportador à parte, fora do escopo obrigatório.
