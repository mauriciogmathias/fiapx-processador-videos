<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# ADR-002 — Página web em HTML, CSS e JavaScript puros

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 14/12/2026; última revisão em 28/12/2026 |
| **Atende** | RF01, RF03, RF07, RL06, RL17 |
| **Relacionados** | [RFC-002 — Mensageria](../rfc/RFC-002-mensageria-sem-perda-de-pedidos.md) |
| **Reúne** | ADRs 0002 e 0011 da numeração antiga |

## Contexto

O enunciado descreve um sistema de back-end. A interface só precisa enviar o vídeo, mostrar o status e baixar o zip, e o status tem de se atualizar sem recarregar a página. O protótipo, mostrado aos investidores, é uma página web.

## Decisão

- **HTML, CSS e JavaScript puros** (módulos ES), servidos pelo nginx, com componentes e variáveis de estilo próprios. O visual segue os sites da FIAP e da POSTECH.
- **Regras separadas da tela:** `regras/` não toca na tela nem na API, e é testada com o executor do próprio Node, sem instalar pacotes.
- **Texto sempre com `textContent`**, nunca com `innerHTML`, o que corrige uma falha do protótipo.
- **Atualização por consulta a cada 5 segundos**, só enquanto houver vídeo em `RECEBIDO` ou `PROCESSANDO`. Ela pausa com a aba escondida, menos durante um envio, porque é a lista que percebe a volta da conexão e retoma o envio. O cache no Redis absorve as consultas repetidas.

## Alternativas consideradas

1. **Flutter:** só substituiria a página, com uma segunda linguagem, sem contribuir para nenhum requisito.
2. **React ou Vue:** dependências e etapa de build sem necessidade para poucas telas.
3. **Server-Sent Events ou WebSocket:** tempo real, mas cada evento da fila chega a uma única réplica, e o usuário pode estar conectado em outra. Exigiria distribuir os eventos entre elas, e conexões longas complicam o desligamento e a escala.

## Consequências

### Positivas

- Nenhuma etapa de build nem dependência no front-end.
- A atualização não exige código extra no servidor e funciona com qualquer número de réplicas.
- Sem vídeo em andamento, a página não consulta nada.

### Negativas

- O status aparece com até 5 segundos de atraso, aceitável para um processamento que leva minutos.
- Os componentes reutilizáveis precisam ser organizados à mão.
- A fonte dos sites da FIAP é paga. No lugar dela vai a Montserrat, de licença livre, guardada no projeto.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
