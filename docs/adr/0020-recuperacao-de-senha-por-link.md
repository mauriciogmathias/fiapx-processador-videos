<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0020 — Recuperação de senha por link no e-mail

- **Status:** aceita em 22/12/2026
- **Atende:** RF06, RL20
- **Complementa:** [ADR 0006](0006-hash-de-senha-pbkdf2.md), [ADR 0010](0010-notificacao-pedida-pelo-servico-de-videos.md) e [ADR 0016](0016-controles-de-seguranca.md)

## Contexto

O acesso é protegido por usuário e senha (RF06). Quem esquece a senha perde o acesso aos vídeos e não consegue se cadastrar de novo com o mesmo e-mail. O serviço de notificação já envia e-mails a partir de uma fila, mas a autenticação não usava o RabbitMQ.

## Decisão

- A pessoa informa o e-mail e recebe um link para criar outra senha. O link vale 30 minutos e funciona uma vez; pedir outro cancela o anterior.
- O código do link é aleatório (`crypto/rand`, pelo menos 128 bits). O banco guarda só o hash SHA-256: quem ler a tabela não consegue usar os links. PBKDF2 não é necessário, porque um código assim não se adivinha por tentativa.
- O código vai depois do `#` do endereço. O navegador não envia essa parte ao servidor, então ela não aparece nos logs nem no cabeçalho `Referer`. O endereço da página vem da configuração (`ENDERECO_PUBLICO`), nunca da requisição.
- Apagar o pedido e trocar a senha são um único comando SQL: dois usos simultâneos do mesmo link nunca passam juntos.
- A resposta é a mesma com ou sem conta para o e-mail, desde que a fila esteja no ar (ver as limitações).
- A autenticação publica o pedido do e-mail direto na fila e espera a confirmação do broker, por até 5 segundos, abrindo uma conexão por pedido. A publicação não para se a pessoa fechar a página: cancelada no meio, ela deixaria a conexão presa no broker. O fechamento da conexão tem até 2 segundos.

## Alternativas consideradas

- **Outbox, como no serviço de vídeos:** guardaria o link em texto no banco. Ela existe para não perder o pedido de processamento (RF05); aqui a pessoa está na página e pode pedir de novo.
- **Conexão permanente com o RabbitMQ:** o login passaria a depender da fila para o serviço subir, por uma rota de uso raro.
- **Enviar o e-mail direto da autenticação:** repetiria o SMTP e as novas tentativas que a notificação já tem.
- **Link sem estado, assinado com HMAC:** dispensaria a tabela, mas não haveria como cancelar o anterior nem garantir o uso único.
- **Mandar uma senha provisória no e-mail:** qualquer pessoa trocaria a senha dos outros só por saber o e-mail deles.

## Consequências

- Sem o RabbitMQ, só o pedido do link falha, com `503`. Cadastro e login continuam funcionando.
- A fila guarda o link até a notificação consumir o pedido. Se todas as tentativas de envio falharem, ele fica em `inspecao.mensagens-mortas` e vence poucos minutos depois. A validade é maior que os cerca de 27 minutos de novas tentativas, para um e-mail atrasado ainda chegar com o link valendo. Se o servidor SMTP travar em vez de recusar, a duração das tentativas se soma às esperas, e a última pode sair com o link já vencido: a pessoa pede outro.
- **Limitações aceitas:** o e-mail do cadastro não é verificado, então quem digitou o endereço de outra pessoa dá a ela o poder de trocar a senha; uma sessão já aberta continua valendo até o token expirar (60 minutos); com conta, a resposta demora um pouco mais, o que ainda permite descobrir pelo tempo se o e-mail tem cadastro (o cadastro também informa isso, com `EMAIL_EM_USO`); pelo mesmo motivo, foi aceito que, com a fila fora do ar, o e-mail com conta receba `503` e o sem conta, `202`.
- As duas rotas dividem com o login o limite de tentativas por IP do nginx (RL18).

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
