# Contratos

Os contratos são a referência entre as frentes de trabalho: com eles definidos, cada serviço e a página web podem ser implementados em paralelo. Mudar um contrato exige atualizar o arquivo correspondente no mesmo PR da mudança no código.

| Contrato | Conteúdo |
|---|---|
| [`openapi/autenticacao.yaml`](openapi/autenticacao.yaml) | Rotas de cadastro, login e senha nova (OpenAPI 3.1) |
| [`openapi/videos.yaml`](openapi/videos.yaml) | Rotas de envio, listagem e download (OpenAPI 3.1) |
| [`eventos.md`](eventos.md) | Topologia do RabbitMQ e formato de cada mensagem |
| [`metricas.md`](metricas.md) | Métricas de cada serviço, com nomes e rótulos |
| [`modelo-de-dados.md`](modelo-de-dados.md) | Tabelas de cada serviço, cache e organização dos arquivos no armazenamento de objetos |

## Convenções comuns

- **Formato:** JSON em UTF-8, com campos em camelCase e em português, sem acento (`nomeUsuario`, `recebidoEm`).
- **Identificadores:** UUID v7, em texto (`0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30`).
- **Datas:** RFC 3339 em UTC (`2026-12-14T18:30:00Z`).
- **Autenticação:** cabeçalho `Authorization: Bearer <token>` em toda rota, exceto cadastro, login, as duas rotas de senha nova e o download com token de download ([ADR 0016](../adr/0016-controles-de-seguranca.md)).
- **Erros:** toda resposta de erro tem o mesmo corpo, com um código estável para a página decidir o que fazer e uma mensagem pronta para mostrar ao usuário:

  ```json
  { "codigo": "ARQUIVO_MUITO_GRANDE", "mensagem": "O vídeo excede o limite de 500 MB." }
  ```

- **Erros comuns a todos os serviços:** `NAO_ENCONTRADO` (404) para rota inexistente e `ERRO_INTERNO` (500) para falha inesperada, com mensagem genérica; a causa fica só no log.
- **Erros do nginx:** `ARQUIVO_MUITO_GRANDE` (413) e `MUITAS_TENTATIVAS` (429) usam o mesmo corpo. Com um serviço fora do ar, o nginx responde `502` ou `504` sem esse corpo, e a página avisa que está sem conexão.
- **Rotas internas:** cada serviço expõe `GET /saude` e `GET /metricas` só na rede interna. Elas não passam pelo nginx e por isso não aparecem no OpenAPI. A saúde responde `200 {"situacao": "disponivel"}` ou, sem as dependências (o banco ou, no processador, o RabbitMQ), `503 {"situacao": "indisponivel"}`.

## Token de acesso (JWT)

Emitido pelo serviço de autenticação e validado, com a chave pública, pelo serviço de vídeos, o único com rotas protegidas ([ADR 0007](../adr/0007-token-jwt-ed25519.md), [ADR 0019](../adr/0019-identificador-ed25519-no-jwt.md)).

| Parte | Conteúdo |
|---|---|
| Cabeçalho | `{"alg": "Ed25519", "typ": "JWT"}`; o validador recusa qualquer outro `alg` (RFC 9864) |
| `iss` | `fiapx-autenticacao` |
| `aud` | `fiapx` |
| `sub` | Identificador do usuário |
| `nomeUsuario` | Nome de usuário |
| `email` | E-mail do cadastro, usado nos avisos de vídeo pronto e de erro |
| `iat` e `exp` | Emissão e expiração, em segundos desde 1970; `exp` = `iat` + 60 minutos |

O token de download é diferente: é opaco para a página, emitido e validado só pelo serviço de vídeos.

## Valores padrão

Os tamanhos, durações e prazos dos serviços mudam por variável de ambiente, salvo quando a tabela diz outra coisa. As regras das filas ficam em [`infra/mensageria/definicoes.json`](../../infra/mensageria/definicoes.json).

| Parâmetro | Valor padrão | Origem |
|---|---|---|
| Tamanho máximo do vídeo | 500 MB | RL08 |
| Tempo máximo de um envio ou de um download | 30 minutos; fixo no código. Um envio de 500 MB precisa de uns 2,3 Mbit/s; o zip pode ser maior que o vídeo e pedir mais | RL08, RF05 |
| Envios ao mesmo tempo, por réplica do serviço de vídeos | 4; os demais recebem `503` com `Retry-After` | RF05 |
| Repetições de um envio que caiu | 3; fixo na página | RF01, RF05 |
| Tentativas de login e de senha nova por IP | 10 por minuto, com folga de 20 seguidas; configurado no nginx | RL18 |
| Duração máxima do vídeo | 10 minutos (600 frames) | RL14 |
| Validade do token de acesso | 60 minutos | [ADR 0007](../adr/0007-token-jwt-ed25519.md) |
| Validade do link de download | 5 minutos; fixo no código | [ADR 0009](../adr/0009-download-por-link-temporario.md) |
| Validade do link de senha nova | 30 minutos, mais que os cerca de 27 min de novas tentativas do e-mail | RL20 |
| Intervalo do polling | 5 segundos; fixo na página | [ADR 0011](../adr/0011-atualizacao-da-lista-por-polling.md) |
| Retenção do zip e do vídeo com `ERRO` | 7 dias | RL15 |
| Intervalo da limpeza periódica | 1 hora | [ADR 0013](../adr/0013-retencao-por-rotina-periodica.md) |
| Margem de segurança para objetos órfãos | 1 hora | [ADR 0013](../adr/0013-retencao-por-rotina-periodica.md) |
| Limite de entregas com falha das filas quorum | 3 no processador (até 4 entregas); 10 em `videos.eventos-status` e `notificacao.pedidos` (cerca de 27 min de novas tentativas); 7 em `videos.mensagens-mortas`, que herda a contagem da fila de origem | RF05, RF08, RL09 |
| Espera antes de cada nova tentativa | 30 s × número de falhas (30 s, 60 s, 90 s), no máximo 5 min | RL09 |
| Tempo máximo do ffmpeg por vídeo | 5 minutos (com 1 CPU, um vídeo pesado de 10 min em 1080p leva 92 s num Mac arm64 e 157 s no Linux x64 do CI; [ADR 0018](../adr/0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md)) | RF05 |
| Tempo de consumo da fila do processador | 10 minutos, sempre maior que o tempo máximo do ffmpeg | RF05 |
