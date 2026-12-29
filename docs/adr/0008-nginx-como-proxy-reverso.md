<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0008 — nginx como proxy reverso

- **Status:** aceita em 14/12/2026; revisada em 22/12/2026, com os números do limite de tentativas, a nova consulta ao DNS e os logs sem o token; e em 23/12/2026, com a página dentro da imagem
- **Atende:** RF05, RT02, RL08, RL18
- **Complementada por:** [ADR 0016](0016-controles-de-seguranca.md), que torna obrigatório o limite de tentativas de login e define os cabeçalhos de segurança

## Contexto

O sistema precisa de um ponto de entrada único que sirva a página, encaminhe cada rota ao serviço certo, distribua a carga entre as réplicas e proteja os serviços com limites de tamanho e timeouts.

## Decisão

**nginx**, imagem oficial com versão fixada, configurado para:

- servir a página web e o cabeçalho `Content-Security-Policy`;
- aceitar uploads um pouco acima de 500 MB (`client_max_body_size`; o padrão é 1 MB);
- **desligar o buffering na rota de upload** (`proxy_request_buffering off`), para o arquivo seguir em streaming até o serviço;
- desligar também o buffering do download (`proxy_buffering off`), para o zip não passar pelo disco do nginx;
- limitar por IP as tentativas de login e de senha nova (`limit_req`, obrigatório pelo [ADR 0016](0016-controles-de-seguranca.md)): 10 por minuto, com folga de 20 seguidas;
- consultar o DNS de novo a cada 2 s (`resolve`), porque um serviço recriado muda de endereço; o mesmo prazo vale depois de uma falha do DNS (`resolver_timeout`).

A página e a configuração vão dentro da imagem (`infra/proxy/Dockerfile`), que roda sem root. O compose usa essa mesma imagem, para testar o que é publicado. No Kubernetes, é um Deployment comum, com os nomes completos dos serviços em `ENDERECO_AUTENTICACAO` e `ENDERECO_VIDEOS`, porque o nginx consulta o DNS sem usar os domínios de busca do pod. Lá os serviços não têm IP próprio (*headless*): o nome devolve o endereço de cada réplica, e o nginx distribui os pedidos entre elas. O nginx fica com uma réplica só, porque o limite de tentativas é contado por processo. Uma diferença para o compose: com o banco fora, as APIs saem do DNS, e a resposta é um `502` do próprio nginx, em HTML, que a página já trata.

## Alternativas consideradas

- **Gateway próprio em Go:** seria um quinto serviço para escrever e testar, reimplementando o que o nginx já faz.
- **Traefik, Envoy ou Kong:** tecnologia nova para o grupo, sem ganho para os requisitos.
- **Controlador ingress-nginx no Kubernetes:** aposentado pelo projeto, sem correções desde março de 2026.

## Consequências

- Nenhum código para o gateway, só configuração.
- Uma mudança na página só aparece depois de construir a imagem de novo, o que leva poucos segundos.
- Sem o buffering desligado, o nginx gravaria os 500 MB em disco antes de repassar.
- Com o serviço de volta, o nginx o reencontra em até 2 s. Com 10 s, a página ficava mais de 4 s com erro depois de o serviço estar pronto. No Linux, sem o `resolver_timeout`, o erro durava até 30 s.
- O log de acesso não guarda a consulta da URL, onde vai o token de download. O de erro guardaria, então nessas rotas ele fica desligado na prática (nível `emerg`).
- Cada serviço valida o próprio token ([ADR 0007](0007-token-jwt-ed25519.md)).
- As métricas do nginx no Prometheus precisariam de um exportador à parte, fora do escopo obrigatório.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
