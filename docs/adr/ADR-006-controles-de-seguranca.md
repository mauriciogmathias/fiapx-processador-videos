<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>

# ADR-006 — Controles de segurança da aplicação

| | |
|---|---|
| **Status** | Aceita |
| **Data** | 14/12/2026; última revisão em 28/12/2026 |
| **Atende** | RF06, RC03, RL03, RL18 |
| **Relacionados** | [RFC-001 — Autenticação](../rfc/RFC-001-estrategia-autenticacao.md), [ADR-003 — Padrão de comunicação](ADR-003-padrao-de-comunicacao.md) |
| **Reúne** | ADR 0016 da numeração antiga |

## Contexto

O sistema recebe arquivos de qualquer pessoa e os entrega ao ffmpeg, guarda senhas e emite tokens. O protótipo aceitava qualquer origem, não autenticava ninguém e montava o cabeçalho de download sem tratar o nome do arquivo.

O objetivo é cobrir os riscos reais com o menor custo: quase todos os controles são a forma correta de escrever um código que já teria de existir.

## Decisão

**Acesso**

- Toda rota exige token, e as exceções são explícitas: cadastro, login, as duas de senha nova e o download, que tem o próprio token. Saúde e métricas só existem na rede interna.
- O token é conferido por inteiro: formato, algoritmo, assinatura antes do conteúdo, validade (com tolerância de 5 segundos entre os relógios), emissor, destino e usuário. O serviço não sobe sem a chave pública.
- O usuário vem sempre do token, nunca do corpo nem da URL. Vídeo de outra pessoa responde "não encontrado".
- A página guarda o token no `sessionStorage`: sobrevive ao recarregar e some ao fechar a aba.

**Entradas e saídas**

- SQL sempre com parâmetros, e corpo JSON com tamanho máximo.
- Senha de 8 a 128 caracteres, sem regras de composição (NIST SP 800-63B).
- O nome do arquivo enviado nunca vira caminho, e é limpo antes de ir para o cabeçalho do download.
- A assinatura do link de download é comparada em tempo constante.
- Os logs dos serviços nunca têm senha, token, o cabeçalho `Authorization` nem o nome ou o e-mail do usuário. Cada linha aponta o vídeo ou o pedido pelo identificador, quando há um.

**ffmpeg**

- Roda sem shell e com tempo máximo.
- O `ffprobe` confere o formato real contra uma lista de permitidos e recusa listas de reprodução, que já foram usadas para fazer o ffmpeg ler arquivos do servidor.

**nginx**

- `Content-Security-Policy` restrita, `Referrer-Policy: no-referrer`, `nosniff`, `no-store` na API e no download, e versão escondida.
- Sem CORS, porque a página e a API ficam na mesma origem.
- Limite de tentativas de login e de senha nova por endereço IP: 10 por minuto, com folga de 20 seguidas.

**E-mails**

- TLS obrigatório, porque eles levam o link de senha nova. A única exceção é o endereço do Mailpit, fixo no `compose.yaml`: trocar o servidor volta a exigir o TLS.

**Infraestrutura e segredos**

- Credenciais próprias em cada componente, nunca as padrão, geradas por script em cada máquina e nunca versionadas.
- No Docker Compose, as portas atendem só a própria máquina. No Kubernetes, só o nginx é acessível de fora do cluster.
- O GitHub bloqueia o push que contenha um segredo.

## Alternativas consideradas

1. **Endurecimento completo**, com sistema de arquivos somente leitura e limite de resolução: exagero para um projeto local de hackathon.
2. **HTTPS local:** alerta do navegador ou mais uma ferramenta em cada máquina.
3. **Token só em memória:** um pouco mais seguro, mas obrigaria novo login a cada recarga. Com `localStorage`, ele sobreviveria ao fechamento do navegador.
4. **TLS também no Mailpit:** exigiria gerar e distribuir um certificado em cada máquina e no CI.

## Consequências

### Positivas

- Os controles são conferidos pelos testes: token adulterado, vencido ou com `alg: none`, usuário tentando ver o vídeo de outro, nome de arquivo malicioso e extensão falsa.

### Negativas

Limitações aceitas:

- O sistema roda só com HTTP, em `localhost`. Um ambiente real usaria TLS no nginx.
- A comunicação interna com banco, filas, cache e armazenamento não usa TLS, porque não sai da rede local.
- O cadastro é aberto, o e-mail não é verificado e o token não pode ser revogado antes de expirar.

---

<kbd>[⬅ Voltar ao README](../../README.md#decisões-de-arquitetura)</kbd>
