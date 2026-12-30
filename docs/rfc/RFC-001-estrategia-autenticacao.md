<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# RFC-001 — Estratégia de autenticação

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 14/12/2026; senha nova por link em 22/12/2026 |
| **Atende** | RF06, RL01, RL02, RL03, RL18, RL20 |
| **Relacionados** | [ADR-003 — Padrão de comunicação](../adr/ADR-003-padrao-de-comunicacao.md), [ADR-006 — Controles de segurança](../adr/ADR-006-controles-de-seguranca.md) |
| **Reúne** | ADRs 0006, 0007, 0019 e 0020 da numeração antiga |

## 1. Contexto e problema

O enunciado pede que o sistema seja protegido por usuário e senha (RF06). O protótipo não tinha login: qualquer pessoa via e baixava os arquivos de todos.

É preciso decidir quatro coisas:

- como guardar a senha;
- como cada serviço sabe quem está fazendo o pedido;
- quem pode emitir essa prova;
- como quem esqueceu a senha volta a entrar. Sem isso, a pessoa perde os vídeos e não consegue se cadastrar de novo com o mesmo e-mail.

## 2. Decisão

### 2.1 Senha com PBKDF2-HMAC-SHA256

Com `crypto/pbkdf2`, da biblioteca padrão do Go: 600.000 iterações (recomendação da OWASP), salt aleatório de 16 bytes por usuário e comparação em tempo constante. O algoritmo, as iterações e o salt ficam gravados junto do hash, então dá para mudar os parâmetros no futuro sem invalidar as senhas existentes.

### 2.2 Um emissor, vários verificadores

O login devolve um **JWT assinado com Ed25519**, uma assinatura de chave pública:

| Quem | Chave | O que pode fazer |
|---|---|---|
| Serviço de autenticação | Privada | Emitir tokens |
| Serviço de vídeos | Pública | Só conferir |

- O validador aceita **somente** `alg` igual a `Ed25519`, sem confiar no que o cabeçalho do token declara. O nome antigo, `EdDSA`, foi marcado como obsoleto pela RFC 9864, de outubro de 2025.
- O token vale 60 minutos, sem renovação automática, e leva o identificador, o nome de usuário e o e-mail.
- O nginx gratuito não valida tokens, então cada serviço valida o que recebe.

### 2.3 Senha nova por link no e-mail

- A pessoa informa o e-mail e recebe um link, que vale 30 minutos e funciona uma vez. Pedir outro cancela o anterior.
- O código do link é aleatório, com pelo menos 128 bits, e o banco guarda só o hash SHA-256 dele. Quem ler a tabela não consegue usar os links.
- O código vai depois do `#` do endereço. O navegador não envia essa parte ao servidor, então ela não aparece nos logs. O endereço da página vem da configuração (`ENDERECO_PUBLICO`), nunca da requisição.
- Apagar o pedido e trocar a senha são um único comando SQL: dois usos simultâneos do mesmo link nunca passam juntos.
- A resposta é a mesma com ou sem conta para o e-mail.
- O pedido do e-mail vai direto para a fila, com confirmação do RabbitMQ em até 5 segundos.

Os diagramas de sequência do login e da senha nova estão no [README](../../README.md#autenticação-e-segurança).

## 3. Alternativas consideradas

### 3.1 Hash da senha

- **Argon2id:** mais resistente a ataques com GPU, mas exige um módulo fora da biblioteca padrão.
- **bcrypt:** também fora da biblioteca padrão, e limita a senha a 72 bytes.

### 3.2 Prova de identidade

- **JWT com HMAC (HS256):** todo serviço que confere teria o segredo e poderia emitir tokens falsos.
- **Validar só no gateway:** inviável com o nginx gratuito.
- **Sessão no servidor:** cada pedido consultaria a autenticação ou o Redis, criando acoplamento.

### 3.3 Senha nova

- **Outbox, como no serviço de vídeos:** guardaria o link em texto no banco. Ela existe para não perder o pedido de processamento (RF05); aqui a pessoa está na página e pode pedir de novo.
- **Conexão permanente com o RabbitMQ:** o login passaria a depender da fila, por uma rota de uso raro.
- **Enviar o e-mail direto da autenticação:** repetiria o SMTP e as novas tentativas que a notificação já tem.
- **Link sem estado, assinado com HMAC:** dispensaria a tabela, mas não daria para cancelar o anterior nem garantir o uso único.
- **Senha provisória por e-mail:** qualquer pessoa trocaria a senha dos outros só por saber o e-mail deles.

## 4. Consequências

### Positivas

- Nenhuma dependência externa na parte mais sensível do sistema.
- Um serviço comprometido, que não seja o de autenticação, não consegue se passar por um usuário.
- A conferência do token não faz chamada de rede: a autenticação fora do ar não derruba quem já entrou.
- Sem o RabbitMQ, só o pedido do link falha, com `503`. Cadastro e login continuam.

### Negativas / riscos

- Cada login custa cerca de 60 ms de CPU (medido num Mac Apple Silicon). É intencional: torna a força bruta cara.
- O token não pode ser revogado antes de expirar. "Sair" só o descarta no navegador, e uma sessão aberta continua valendo depois da troca de senha, por até 60 minutos.
- O e-mail do cadastro não é verificado: quem digitou o endereço de outra pessoa dá a ela o poder de trocar a senha.
- Dá para descobrir se um e-mail tem conta: o cadastro informa `EMAIL_EM_USO`, a resposta do pedido de link demora um pouco mais quando há conta e, com a fila fora do ar, só ela recebe `503`.
- A fila guarda o link até o e-mail sair. Se todas as tentativas falharem, ele fica nas mensagens mortas e vence poucos minutos depois.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
