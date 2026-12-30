<kbd>[⬅ Voltar ao README](README.md)</kbd>

# Como contribuir

Convenções do time para todo código, teste, commit e Pull Request deste repositório. Elas são conferidas na revisão de cada PR.

## Fonte da verdade e requisitos

- A especificação do hackathon (PDF da FIAP) é a fonte da verdade.
- Os requisitos do PDF têm os identificadores RF (funcionais), RT (técnicos) e RC (conceitos do desafio). Os requisitos levantados pelo grupo têm o identificador RL.
- O PDF apresenta os seus requisitos como "alguns dos pré-requisitos esperados", e espera que o grupo faça o levantamento de requisitos. **Levantar** um requisito (identificar o que um requisito do PDF exige na prática) é esperado. **Inventar** um requisito (sem ligação com o PDF, ou apresentado como se fosse do PDF) não é.
- Todo requisito levantado ou decisão técnica nova precisa: citar o requisito do PDF de origem; ser discutido com o grupo antes de entrar; e ser registrado na descrição do PR, e também num [ADR ou numa RFC](README.md#decisões-de-arquitetura) quando for uma decisão de arquitetura. Se uma decisão mudar, revise o documento dela, com a data e o motivo.
- Mudou uma rota, um evento, uma tabela, uma métrica ou um limite? Atualize a documentação no mesmo PR: o README e os [contratos](docs/contratos.md), com os arquivos YAML da API.

## Go

- Versão estável mais recente do Go, fixada no `go.mod` e nas imagens Docker.
- Biblioteca padrão primeiro: `net/http`, `log/slog`, `archive/zip`, `os/exec`, `crypto/pbkdf2`, `crypto/subtle`, `crypto/ed25519`, `uuid`, `net/smtp`, `testing`. Não usamos Gin nem outros frameworks web.
- Todo código precisa passar em `gofmt`, `go vet` e `golangci-lint` (versão fixada no CI, com os linters `errcheck`, `unused`, `staticcheck`, `govet` e `ineffassign`). Eles verificam erros ignorados, código morto e uso de APIs depreciadas.

## Dependências externas

- Só em último caso. Se der para implementar com a biblioteca padrão sem muita complexidade, implemente.
- Dependência só quando fazer à mão for realmente complexo ou arriscado (criptografia, protocolos binários como o do PostgreSQL ou o AMQP, SDKs). Proponha ao grupo com a justificativa e a alternativa sem dependência antes de adicionar.
- Dependência aprovada fica isolada na camada de infraestrutura, atrás de uma interface. O domínio nunca depende dela.

## Arquitetura

- O repositório tem duas partes: `backend/`, com tudo o que é Go (os serviços e o módulo `compartilhado`), e `frontend/`, com a página web. `infra/`, `docs/` e o `compose.yaml` ficam na raiz, porque servem às duas.
- Clean Architecture em cada serviço: `internal/dominio`, `internal/casosdeuso`, `internal/adaptadores`, `internal/infraestrutura`, com a composição das dependências em `cmd/`.
- As dependências apontam sempre para dentro. O domínio é Go puro: não importa HTTP, banco, fila, frameworks nem módulos externos.
- Cada serviço tem o seu próprio schema no banco. Serviços não acessam o banco uns dos outros; comunicam-se por HTTP ou por eventos.
- Código usado por mais de um serviço fica no módulo `compartilhado` (token de acesso, migrações, respostas HTTP, servidor, configuração, conexão com o banco, contrato dos eventos, mensageria com o RabbitMQ e armazenamento de objetos). Só vai para lá o que já é usado, ou certamente será, por dois serviços ou mais.

## Banco de dados

- Cada serviço usa um usuário de banco com permissão **só no próprio schema**.
- As migrações ficam em `backend/servicos/<servico>/migracoes/`, em SQL puro, numeradas em ordem (`0001_cria_tabela_usuarios.sql`, `0002_...`), e são aplicadas pelo próprio serviço na inicialização.
- Migrações são **só para a frente**: nunca altere uma migração que já foi integrada à `develop`. Para mudar o esquema, crie uma nova.

## Variáveis de ambiente

- Toda variável nova que precise estar no `.env` entra no `.env.example`, com um comentário dizendo para que serve: **sem valor** quando for segredo (o `infra/criar_arquivo_env.sh` gera um aleatório) e **com valor** quando for uma configuração sem segredo.
- Configuração com valor padrão no código (como `INTERVALO_RETENCAO`) não precisa entrar no `.env.example`.
- No `compose.yaml`, use `${VARIAVEL:?defina no .env}`: sem a variável, o compose recusa subir e diz qual falta.
- Toda mudança num serviço do `compose.yaml` (variável, versão de imagem, prazo de encerramento) entra também no arquivo dele em `infra/kubernetes/`.
- O CI roda o mesmo script, então uma variável nova do `.env.example` chega ao CI sem mudança no workflow.
- Nunca reaproveite o nome de uma variável com outro significado. O script não altera valores que já existem, e o `.env` de cada integrante ficaria com o valor antigo.
- No PR que acrescenta uma variável, a seção **Como verificar** avisa o time para rodar `infra/criar_arquivo_env.sh` depois do merge. O passo a passo completo está no README, em "Variáveis de ambiente".

## Interface web

- HTML, CSS e JavaScript puros (módulos ES), sem frameworks nem bibliotecas.
- Em `frontend/pagina/scripts/`, `regras/` guarda as regras e o estado, sem tocar na tela nem chamar a API; `tela/` desenha e lê a página; `servico.js` é o único que chama a API; `principal.js` liga as partes. Só `frontend/pagina/` é publicada pelo nginx.
- Design system próprio em CSS (variáveis de cores, tipografia e espaçamentos, e componentes reutilizáveis), usado em todas as telas.
- Nunca injete texto vindo do servidor ou do usuário com `innerHTML`; use `textContent` e criação de elementos.

## Segurança

As regras abaixo são a forma de escrever o código, não funcionalidades à parte. Detalhes e motivos no [ADR-006](docs/adr/ADR-006-controles-de-seguranca.md).

- Toda rota exige token por padrão; rotas públicas são exceções explícitas.
- O usuário vem sempre do token, nunca do corpo nem da URL. Vídeo de outro usuário responde "não encontrado".
- SQL sempre com parâmetros, nunca montado por concatenação.
- O nome do arquivo enviado nunca vira caminho, e é limpo antes de ir para um cabeçalho.
- Nunca registre em log senha, token nem o cabeçalho `Authorization`.
- Comparações de segredos com `hmac.Equal` ou `subtle.ConstantTimeCompare`.
- Comandos externos (ffmpeg, ffprobe) sempre com `exec.CommandContext` e lista de argumentos, nunca por shell.
- Nada de credenciais padrão nos serviços de infraestrutura, nem portas expostas além do necessário.

## Clean Code

- Funções, tipos e componentes pequenos, cada um com uma única responsabilidade.
- Nada de código duplicado, números mágicos ou código morto.
- Código autoexplicativo. Comentários só para explicar o "porquê", nunca o "o quê".
- Tratamento de erros claro e explícito. Nunca ignore um erro retornado.

## Nomenclatura

- Nomes **extremamente descritivos**, em português, sem acento nem cedilha.
- Proibido abreviar ou usar nomes curtos, **mesmo quando a convenção do Go usa**:

  | Não use | Use |
  |---|---|
  | `ctx` | `contexto` |
  | `err` | `erro` |
  | `r`, `w` | `requisicao`, `escritorResposta` |
  | `s` (receptor) | `servicoVideos` |
  | `x`, `tmp`, `val`, `res`, `aux`, `p`, `qtd`, `btn`, `lst`, `dados` | um nome que diga o que a variável guarda |

- Em Go, a primeira letra define a visibilidade: não exportados em camelCase (`calcularPrecoFinal`), exportados em PascalCase (`CalcularPrecoFinal`). Tipos em PascalCase (`ServicoVideos`).
- Funções e métodos começam com verbo e dizem exatamente o que fazem (`calcularPrecoFinalCarro`).
- Arquivos `.go` em snake_case (`repositorio_videos.go`); pacotes em minúsculas, sem underscore (`casosdeuso`).
- JavaScript: as mesmas regras, com variáveis e funções em camelCase.

## Testes

- Testes unitários para as regras de negócio (domínio e casos de uso) com o pacote `testing`, e testes de integração para os adaptadores.
- Subtestes com nomes que dizem exatamente o que é verificado:

  ```go
  t.Run("deve rejeitar video maior que o limite de tamanho", func(t *testing.T) { ... })
  ```

- Toda funcionalidade nova vem com os seus testes, e todos os testes precisam passar no CI antes do merge.
- Comandos, dentro da pasta do serviço:
  - todos os testes: `go test ./...`
  - com cobertura: `go test -cover ./...`
  - um subteste: `go test ./internal/casosdeuso -run 'TestEnviarVideo/deve_rejeitar_video_maior_que_o_limite_de_tamanho'` (no `-run`, os espaços do nome viram `_`)
- Página: as regras (`frontend/pagina/scripts/regras/`) e a comunicação com a API (`servico.js`) têm testes em `frontend/testes/`, com o `node:test`, sem pacotes. O README mostra o comando.
- Testes de integração usam o pacote `backend/compartilhado/bancodedados/bancodetestes`, que cria um schema temporário por teste; sem a variável `URL_BANCO_TESTES`, eles são pulados. Testes ponta a ponta ficam em `backend/servicos/<servico>/testes/` e chamam o serviço rodando no compose. O README mostra como rodar os dois.

## Branches

- `main` e `develop` são **permanentes** e ninguém faz commit direto nelas. As duas são protegidas no GitHub: o push direto é recusado, inclusive para administradores, e push forçado e exclusão estão bloqueados. O merge do PR não exige aprovação.
  - `main`: versão estável, a que será entregue. Recebe código **só por PR vindo da `develop`**. Cada merge nela publica as imagens no GHCR, depois de todas as verificações passarem.
  - `develop`: integração do trabalho do time. Recebe código **só por PR vindo das branches de trabalho**.
- Todo trabalho começa numa branch criada a partir da `develop` atualizada e volta para ela por PR:

  ```bash
  git switch develop
  git pull
  git switch -c feat/envio-varios-videos
  ```

- Nome da branch: `<tipo>/<descricao>`, com os mesmos tipos dos commits (`feat`, `fix`, `test`, `docs`, `chore`...), em português, sem acento, com as palavras separadas por hífen. Exemplos: `feat/envio-varios-videos`, `fix/transicao-status-fora-de-ordem`, `docs/fluxo-de-branches`.
- Todos os PRs são integrados com **merge commit**, que preserva os commits pequenos de cada branch. *Squash* e *rebase* estão desativados no repositório. No PR da `develop` para a `main`, o *squash* faria as duas branches divergirem e geraria conflitos nos PRs seguintes.
- A branch de trabalho **não** é apagada automaticamente depois do merge. A exclusão é feita manualmente, depois, por quem for responsável por ela.

## Git e Pull Requests

- Commits pequenos, cada um com uma única mudança lógica.
- [Conventional Commits](https://www.conventionalcommits.org/) com a descrição em português, sem acento, e o identificador do requisito quando ajudar a rastrear:
  - `feat: adiciona envio de varios videos de uma vez (RL04)`
  - `fix: corrige transicao de status fora de ordem (RL16)`
  - `test: adiciona testes do caso de uso de cadastro`
  - `docs: atualiza analise do projeto`
  - `chore: ajusta configuracao do CI`
- Todo commit tem um **corpo curto** (2 a 5 linhas ou tópicos), separado do título por uma linha em branco, explicando **o que mudou e por quê**. O corpo segue o padrão do título: português, sem acento. Exemplo:

  ```
  feat: adiciona envio de varios videos de uma vez (RL04)

  Permite selecionar varios arquivos na pagina de envio. Cada video
  vira um processamento independente, com o proprio status na lista.
  ```

- Todo PR tem uma descrição curta e explicativa, com as seções:
  - **Resumo:** 1 ou 2 frases com o objetivo do PR;
  - **O que muda:** tópicos curtos por arquivo ou assunto;
  - **Pendências** ou **Como verificar:** só quando houver.

  O objetivo é que quem ler entenda o que foi feito sem abrir o código e sem textos longos.
- Nunca faça commit de segredos (chaves, senhas, tokens, `.env`). Use variáveis de ambiente e um `.env.example` sem valores reais.
- Nunca faça `push --force` nem reescreva o histórico da `main`.
- Antes de abrir um PR: o código compila, `gofmt`, `go vet` e `golangci-lint` passam, e os testes passam.
- Na revisão do PR, confira também as convenções deste arquivo (nomes, camadas, testes, dependências), porque nem todas são verificadas pelas ferramentas.

---

<kbd>[⬅ Voltar ao README](README.md)</kbd>
