<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# ADR-005 — Download por link temporário e retenção dos arquivos

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 14/12/2026 |
| **Atende** | RF03, RF05, RL03, RL15 |
| **Relacionados** | [RFC-003 — Banco e armazenamento](../rfc/RFC-003-banco-e-armazenamento.md) |
| **Reúne** | ADRs 0009 e 0013 da numeração antiga |

## Contexto

O zip só pode ser baixado pelo dono. Um link comum não envia o cabeçalho com o token, e o zip pode ter vários GB, então não cabe na memória do navegador.

Os arquivos também não podem ficar para sempre. Além dos vencidos, sobram os que nenhum fluxo apagou, como o de um envio cuja transação falhou.

## Decisão

**Download**

- A página pede um link, enviando o token. O serviço de vídeos confere se o vídeo é do usuário e está `CONCLUIDO`, e devolve uma URL assinada com HMAC, válida por 5 minutos e só para aquele vídeo.
- O navegador abre a URL, e o serviço transmite o zip em streaming.

**Retenção**

- O vídeo original é apagado quando o processamento conclui. O zip e o vídeo com `ERRO` ficam 7 dias, prazo configurável.
- Uma **rotina periódica** no serviço de vídeos apaga os vencidos, registra a expiração no banco e apaga os arquivos órfãos, depois de uma margem que protege os envios em andamento.
- Um *advisory lock* garante que só uma réplica limpe por vez.
- O status não muda. O download de um zip vencido responde `410 Gone`.

## Alternativas consideradas

1. **Baixar com `fetch`:** carrega o zip inteiro na memória do navegador.
2. **Token em cookie:** mudaria a autenticação de toda a API e exigiria proteção contra CSRF.
3. **URL pré-assinada do armazenamento:** exporia o armazenamento ao navegador, e a assinatura depende do endereço, o que costuma quebrar atrás de proxy.
4. **Regras de ciclo de vida do armazenamento:** apagam sozinhas, mas o banco não fica sabendo, e o vídeo continuaria aparecendo como disponível.

## Consequências

### Positivas

- O armazenamento nunca fica exposto.
- O banco e o armazenamento ficam coerentes, e uma falha ao apagar é corrigida no ciclo seguinte.

### Negativas

- O link pode aparecer no histórico do navegador, mas expira em minutos e só serve para aquele arquivo.
- O download passa pelo serviço de vídeos, que gasta rede com ele.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
