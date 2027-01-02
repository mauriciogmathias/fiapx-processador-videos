<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# ADR-003 — Padrão de comunicação entre os componentes

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 14/12/2026; última revisão em 30/12/2026, com a comparação com chamadas HTTP entre os serviços |
| **Atende** | RF05, RF08, RC04, RL10, RL18, RL19 |
| **Relacionados** | [RFC-001 — Autenticação](../rfc/RFC-001-estrategia-autenticacao.md), [RFC-002 — Mensageria](../rfc/RFC-002-mensageria-sem-perda-de-pedidos.md), [ADR-006 — Controles de segurança](ADR-006-controles-de-seguranca.md) |
| **Reúne** | ADRs 0008 e 0010 da numeração antiga |

## Contexto

A página fala com dois serviços, e os quatro serviços precisam trocar informações. É preciso definir o que é síncrono, o que é assíncrono e por onde se entra no sistema.

## Decisão

1. **Página → sistema: HTTP/REST com JWT, por uma entrada só, o nginx.** Ele serve a página, encaminha cada rota ao serviço certo, distribui a carga entre as réplicas e limita o tamanho dos arquivos e as tentativas de login e de senha nova.
2. **Serviço → serviço: só eventos no RabbitMQ.** Nenhum serviço chama outro por HTTP. Se o destino estiver fora do ar, a mensagem espera, e quem publicou segue trabalhando.
3. **Autenticação desacoplada por chave pública:** o serviço de vídeos confere o token sozinho, sem chamada de rede ([RFC-001](../rfc/RFC-001-estrategia-autenticacao.md)).
4. **O aviso por e-mail é pedido pelo serviço de vídeos**, e não pelo processador. O e-mail do dono vem do token e fica gravado com o vídeo. Quando o status final é **confirmado**, o pedido entra na outbox, na mesma transação, com tudo o que o e-mail precisa.
5. **Notificação → servidor de e-mail: SMTP com TLS.** Se ele falhar, o pedido volta para a fila.

Detalhes do nginx que importam:

- O arquivo passa em streaming no envio e no download, sem ser gravado no disco dele.
- O DNS é consultado de novo a cada 2 s, porque um serviço recriado muda de endereço.
- O log de acesso não guarda a consulta da URL, onde vai o token de download.
- A página e a configuração vão dentro da imagem, a mesma no Docker Compose e no Kubernetes.

## Alternativas consideradas

1. **Gateway próprio em Go:** um quinto serviço, para reimplementar o que o nginx já faz.
2. **Traefik, Envoy ou Kong:** tecnologia nova para o grupo, sem ganho para os requisitos.
3. **Controlador ingress-nginx no Kubernetes:** aposentado pelo projeto, sem correções desde março de 2026.
4. **Chamadas HTTP entre os serviços:** quem chama para quando o outro para, e um pico passa de um para o outro.
5. **Notificação consultando a autenticação para saber o e-mail:** o mesmo acoplamento, e ainda exigiria autenticação entre serviços.
6. **E-mail do usuário em todos os eventos:** espalharia dado pessoal pela fila e pelo processador.

## Consequências

### Positivas

- Um serviço fora do ar atrasa o trabalho, mas não o perde.
- O processador não recebe nenhum dado pessoal.
- O aviso é pedido uma única vez por vídeo, porque `CONCLUIDO` e `ERRO` são finais.

### Negativas

- O resultado não é imediato: a página precisa consultar o status ([ADR-002](ADR-002-pagina-web-sem-frameworks.md)).
- Seguir um vídeo por vários serviços exige rastreamento ([ADR-007](ADR-007-observabilidade.md)).
- Quem envia vários vídeos recebe um e-mail por vídeo.
- O nginx fica com uma réplica, porque conta o limite de tentativas em memória.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
