<kbd>[⬅ Voltar ao README](../../README.md)</kbd>

[Requisitos](../requisitos.md) · [Arquitetura](../arquitetura.md) · [Fluxos](../fluxos.md) · [API](../api.md) · [Eventos](../eventos.md) · [Banco de dados](../banco-de-dados.md) · [Decisões](README.md)

# ADR 0016 — Controles de segurança da aplicação

- **Status:** aceita em 14/12/2026; revisada em 23/12/2026, com o TLS obrigatório no envio de e-mails e o registro da comunicação interna sem TLS; e em 28/12/2026, com os controles que já existem no código
- **Atende:** RF06, RL03, RL18, RC03
- **Complementa:** [ADR 0008](0008-nginx-como-proxy-reverso.md), cujo limite de tentativas de login passa de desejável a obrigatório
- **Complementada por:** [ADR 0019](0019-identificador-ed25519-no-jwt.md) (`alg` passa a ser `Ed25519`) e [ADR 0020](0020-recuperacao-de-senha-por-link.md) (as duas rotas de senha nova também dispensam o token)

## Contexto

O PDF pede um sistema protegido por usuário e senha (RF06) e qualidade de software (RC03). O sistema recebe arquivos de qualquer pessoa e os entrega ao ffmpeg, guarda senhas e emite tokens. O projeto base aceitava qualquer origem (CORS `*`), não autenticava ninguém e montava o cabeçalho de download sem tratar o nome do arquivo.

O objetivo é cobrir os riscos reais com o menor custo: quase todos os controles abaixo são a forma correta de escrever um código que já teria de ser escrito, e não funcionalidades novas.

## Decisão

**Autenticação e acesso**
- Validação completa do token: 3 partes em base64url, `alg` igual a `Ed25519` ([ADR 0019](0019-identificador-ed25519-no-jwt.md)), assinatura conferida antes de ler as claims, `exp`, `iss`, `aud` e `sub` verificados, com tolerância de relógio de poucos segundos. O serviço não sobe sem a chave pública.
- Rotas protegidas por padrão: toda rota exige token, e as exceções são explícitas (cadastro, login, as duas rotas de senha nova, download com o token de download, e saúde e métricas, que só existem na rede interna).
- O usuário vem sempre do token, nunca do corpo nem da URL. Vídeo de outro usuário responde "não encontrado".
- Rotas de métricas e de saúde não passam pelo nginx.
- Limite de tentativas de login por IP no nginx (`limit_req`).
- A página guarda o token no `sessionStorage`: sobrevive ao recarregar e some ao fechar a aba.

**Entradas e saídas**
- SQL sempre com parâmetros.
- Corpo JSON com tamanho máximo. Senha de 8 a 128 caracteres, sem regras de composição (NIST SP 800-63B). Nome de usuário e e-mail com formato e tamanho validados.
- O nome do arquivo enviado nunca vira caminho (a chave no armazenamento é o UUID) e é limpo antes de ir para o cabeçalho `Content-Disposition`.
- Token de download comparado com `hmac.Equal`.
- Logs nunca registram senha, token nem o cabeçalho `Authorization`; o usuário aparece pelo identificador.

**E-mails**
- TLS obrigatório (STARTTLS, com o certificado conferido): os e-mails levam o link de senha nova ([ADR 0020](0020-recuperacao-de-senha-por-link.md)), que serve a quem o interceptar. Se o servidor não oferece TLS, o e-mail não é enviado.
- A única exceção é o endereço do Mailpit, fixo no `compose.yaml`: os e-mails de teste não saem da máquina. Como ela vale para um endereço, e não para qualquer servidor, trocar o servidor volta a exigir o TLS.

**nginx**
- `Content-Security-Policy` restrita, `Referrer-Policy: no-referrer` (o token de download não vaza para outros sites), `X-Content-Type-Options: nosniff`, `server_tokens off` e `Cache-Control: no-store` na API e no download.
- Sem CORS: a página e a API ficam na mesma origem.

**ffmpeg**
- Executado sem shell, com tempo máximo de execução.
- O `ffprobe` confere o formato contra uma lista de formatos permitidos, recusando listas de reprodução (como HLS e concat), que já foram usadas para fazer o ffmpeg ler arquivos do servidor.

**Infraestrutura e segredos**
- Credenciais próprias para PostgreSQL, RabbitMQ, Redis, SeaweedFS e Grafana, nunca as padrão (`guest/guest`).
- No Docker Compose, todas as portas ficam presas a `127.0.0.1`. A aplicação (página e API) tem uma única entrada, o nginx; as portas da infraestrutura e dos serviços servem só ao desenvolvimento e aos testes. No Kubernetes, só o nginx é acessível de fora do cluster.
- Chaves Ed25519 e HMAC geradas por script local e nunca versionadas; `.env.example` sem valores reais; Secrets do Kubernetes criados por comando.
- Detecção de segredos e bloqueio de push com segredo do GitHub ativos no repositório.

## Alternativas consideradas

- **Endurecimento completo** (sistema de arquivos somente leitura, limite de resolução, `govulncheck`, documento de segurança separado): avaliado como exagero para um projeto local de hackathon. Fica na faixa desejável.
- **TLS também no Mailpit:** dispensaria a exceção, mas exigiria gerar um certificado e distribuí-lo em cada máquina e no CI.
- **Token em memória:** um pouco mais seguro, mas obrigaria novo login a cada recarga. **`localStorage`:** o token sobreviveria ao fechamento do navegador.
- **HTTPS local** (certificado autoassinado ou mkcert): alerta do navegador no vídeo ou mais uma ferramenta em cada máquina.

## Consequências

- Os testes de segurança são os próprios testes unitários e de integração: token adulterado, expirado ou com `alg: none`; usuário B tentando ver ou baixar o vídeo do A; nome de arquivo malicioso; extensão falsa.
- **Limitações aceitas e documentadas:** o sistema roda só com HTTP em `localhost` (um ambiente real usaria TLS no nginx); a comunicação dos serviços com o banco, as filas, o cache e o armazenamento não usa TLS, porque fica na rede interna do ambiente local (um ambiente real usaria); cadastro aberto e e-mail não verificado; token sem revogação antes de expirar.

---

<kbd>[⬅ Todas as decisões](README.md)</kbd> <kbd>[⬅ Voltar ao README](../../README.md)</kbd>
