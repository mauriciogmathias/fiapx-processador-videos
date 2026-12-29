<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0013 — Retenção por rotina periódica

- **Status:** aceita em 14/12/2026; revisada em 28/12/2026, com o nome do armazenamento atual
- **Atende:** RL15, RF05

## Contexto

O vídeo original é apagado na conclusão, e o zip e o vídeo com `ERRO` ficam guardados por um prazo configurável (RL15). Também sobram arquivos que nenhum fluxo apagou: objetos órfãos de um envio cuja transação falhou e vídeos originais que não puderam ser apagados na hora.

## Decisão

Uma **rotina periódica no serviço de vídeos**, protegida por *advisory lock* para rodar em uma réplica por vez, que:

- apaga do armazenamento os zips e os vídeos com `ERRO` fora do prazo e registra a expiração no banco;
- apaga os objetos órfãos, só depois de uma margem de segurança, para não atingir um envio em andamento;
- apaga os vídeos originais de `CONCLUIDO` que ficaram para trás.

O status continua `CONCLUIDO` ou `ERRO`; o download de um zip expirado responde `410 Gone` com mensagem clara.

## Alternativas consideradas

- **Regras de ciclo de vida do armazenamento:** apagam sozinhas, mas o banco não fica sabendo, e o vídeo continuaria aparecendo como baixável.

## Consequências

- O banco e o armazenamento ficam coerentes.
- O ciclo de vida do status (RL06) não muda.
- Falhas pontuais ao apagar arquivos são corrigidas no ciclo seguinte.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
