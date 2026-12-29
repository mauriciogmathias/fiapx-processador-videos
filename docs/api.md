<kbd>[⬅ Voltar ao README](../README.md)</kbd>

[Requisitos](requisitos.md) · [Arquitetura](arquitetura.md) · [Fluxos](fluxos.md) · **API** · [Eventos](eventos.md) · [Banco de dados](banco-de-dados.md) · [Decisões](adr/README.md)

# API

As rotas do sistema e como chamá-las. Tudo passa por `http://localhost:8080`. As rotas com 🔒 exigem o cabeçalho `Authorization: Bearer <token>`.

- [Contratos completos](#contratos-completos)
- [Rotas de autenticação](#rotas-de-autenticação)
- [Rotas de vídeos](#rotas-de-vídeos)
- [Convenções](#convenções)
- [Token de acesso (JWT)](#token-de-acesso-jwt)

## Contratos completos

Os corpos, os campos e os exemplos estão em OpenAPI 3.1. O Swagger UI mostra cada contrato formatado, no navegador. Ele é um site público que só lê o arquivo, então o botão de testar não funciona por lá.

| Serviço | Ver formatado | Arquivo |
|---|---|---|
| Autenticação | [Abrir no Swagger UI](https://petstore.swagger.io/?url=https://raw.githubusercontent.com/mauriciogmathias/fiapx-processador-videos/main/docs/api-autenticacao.yaml) | [`api-autenticacao.yaml`](api-autenticacao.yaml) |
| Vídeos | [Abrir no Swagger UI](https://petstore.swagger.io/?url=https://raw.githubusercontent.com/mauriciogmathias/fiapx-processador-videos/main/docs/api-videos.yaml) | [`api-videos.yaml`](api-videos.yaml) |

Mudar uma rota exige atualizar o contrato no mesmo Pull Request.

## Rotas de autenticação

| Rota | O que faz | Sucesso | Erros |
|---|---|---|---|
| `POST /api/autenticacao/cadastro` | Cria a conta e já devolve o token | `201` | `400` campo inválido, `409` nome ou e-mail em uso |
| `POST /api/autenticacao/login` | Devolve o token | `200` | `400` corpo inválido, `401` nome ou senha incorretos, `429` muitas tentativas |
| `POST /api/autenticacao/recuperacao-senha` | Envia por e-mail o link de senha nova. A resposta é a mesma se a conta não existir | `202` | `400` e-mail inválido, `429` muitas tentativas, `503` envio indisponível, só quando a conta existe |
| `POST /api/autenticacao/nova-senha` | Troca a senha com o código do link | `204` | `400` senha ou link inválido, `429` muitas tentativas |

## Rotas de vídeos

| Rota | O que faz | Sucesso | Erros |
|---|---|---|---|
| 🔒 `POST /api/videos` | Recebe um vídeo, no campo `arquivo` | `202` | `400` sem arquivo ou com o `Codigo-Envio` inválido, `413` acima de 500 MB, `415` não é um vídeo aceito, `503` servidor cheio, com `Retry-After` |
| 🔒 `GET /api/videos` | Lista os vídeos do usuário, com o status | `200` | — |
| 🔒 `POST /api/videos/{idVideo}/link-download` | Gera o link temporário do `.zip` | `200` | `404` não existe ou é de outro usuário, `409` ainda não concluiu, `410` prazo encerrado |
| `GET /api/videos/{idVideo}/arquivo` | Baixa o `.zip`, com o token que vem no link | `200` | `403` link inválido ou vencido, `410` prazo encerrado |

Toda rota com 🔒 responde `401` sem um token válido. O envio aceita ainda o cabeçalho `Codigo-Envio`: repetir um envio com o mesmo código nunca cria um segundo vídeo.

## Convenções

- **Formato:** JSON em UTF-8, com campos em camelCase e em português, sem acento (`nomeUsuario`, `recebidoEm`).
- **Identificadores:** UUID v7, em texto (`0193f0d2-5c1e-7a3b-9d4f-2b6c8e1a7f30`).
- **Datas:** RFC 3339 em UTC (`2026-12-14T18:30:00Z`).
- **Autenticação:** cabeçalho `Authorization: Bearer <token>` em toda rota, exceto cadastro, login, as duas rotas de senha nova e o download com token de download ([ADR 0016](adr/0016-controles-de-seguranca.md)).
- **Erros:** toda resposta de erro tem o mesmo corpo, com um código estável para a página decidir o que fazer e uma mensagem pronta para mostrar ao usuário:

  ```json
  { "codigo": "ARQUIVO_MUITO_GRANDE", "mensagem": "O vídeo excede o limite de 500 MB." }
  ```

- **Erros comuns a todos os serviços:** `NAO_ENCONTRADO` (404) para rota inexistente e `ERRO_INTERNO` (500) para falha inesperada, com mensagem genérica; a causa fica só no log.
- **Erros do nginx:** `ARQUIVO_MUITO_GRANDE` (413) e `MUITAS_TENTATIVAS` (429) usam o mesmo corpo. Com um serviço fora do ar, o nginx responde `502` ou `504` sem esse corpo, e a página avisa que está sem conexão.
- **Rotas internas:** cada serviço expõe `GET /saude` e `GET /metricas` só na rede interna. Elas não passam pelo nginx e por isso não aparecem no OpenAPI. A saúde responde `200 {"situacao": "disponivel"}` ou, sem as dependências (o banco ou, no processador, o RabbitMQ), `503 {"situacao": "indisponivel"}`.

## Token de acesso (JWT)

Emitido pelo serviço de autenticação e validado, com a chave pública, pelo serviço de vídeos, o único com rotas protegidas ([ADR 0007](adr/0007-token-jwt-ed25519.md), [ADR 0019](adr/0019-identificador-ed25519-no-jwt.md)).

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

---

<kbd>[⬅ Voltar ao README](../README.md)</kbd>
