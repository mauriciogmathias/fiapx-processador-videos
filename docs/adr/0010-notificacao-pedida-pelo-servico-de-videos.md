<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0010 — Notificação pedida pelo serviço de vídeos

- **Status:** aceita em 14/12/2026; revisada em 22/12/2026, para avisar também quando o vídeo fica pronto (RL19)
- **Atende:** RF08, RL10, RL16, RL19

## Contexto

Quando um vídeo termina, o serviço de notificação precisa do e-mail do dono. O processador, que conhece o resultado, não tem dados do usuário, e os eventos dele podem chegar repetidos ou atrasados.

## Decisão

O e-mail vem do token no envio e fica gravado com o vídeo. Quando a máquina de estados **confirma** a transição para `CONCLUIDO` ou `ERRO`, o serviço de vídeos grava, na mesma transação, um pedido de notificação na outbox, com o e-mail e o resultado: a quantidade de frames e o prazo do zip, ou uma mensagem amigável. O serviço de notificação consome esse pedido e envia o e-mail via SMTP (Mailpit na demonstração). Se o SMTP falhar, o pedido volta para nova tentativa pela espera embutida das filas quorum ([ADR 0018](0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md)).

## Alternativas consideradas

- **E-mail em todos os eventos, desde o envio:** espalharia dado pessoal pela fila e pelo processador.
- **Notificação consulta a autenticação por HTTP:** acoplamento síncrono e autenticação entre serviços.
- **Notificação mantém uma cópia dos usuários:** a autenticação passaria a publicar eventos, com outbox própria.

## Consequências

- Quem envia vários vídeos recebe um e-mail por vídeo. Agrupar exigiria saber quando um lote termina, e o sistema não tem o conceito de lote.
- O processador não recebe dados pessoais.
- O e-mail é pedido uma única vez por vídeo, porque `CONCLUIDO` e `ERRO` são finais. O mesmo registro, por vídeo, serve para os dois avisos.
- A mensagem ao usuário é um texto do sistema, nunca a saída do ffmpeg.
- O diagrama de containers mostra a notificação consumindo do serviço de vídeos, e não do processador.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
