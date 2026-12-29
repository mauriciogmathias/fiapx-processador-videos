<kbd>[⬅ Voltar ao README](../README.md)</kbd>

**Requisitos** · [Arquitetura](arquitetura.md) · [Fluxos](fluxos.md) · [API](api.md) · [Eventos](eventos.md) · [Banco de dados](banco-de-dados.md) · [Decisões](adr/README.md)

# Requisitos

O que o sistema precisa fazer e onde cada ponto foi atendido. Os identificadores aparecem nos testes, nos commits e nos outros documentos.

- **RF, RT e RC** vêm do enunciado do hackathon (PDF da FIAP).
- **RL** são os requisitos levantados pelo grupo. O enunciado apresenta a própria lista como "alguns dos pré-requisitos esperados", para ajudar na etapa de levantamento (p. 3). Cada um nasce de um requisito do enunciado, indicado na tabela.

- [Requisitos do enunciado](#requisitos-do-enunciado)
- [Requisitos levantados pelo grupo](#requisitos-levantados-pelo-grupo)
- [Limites e valores padrão](#limites-e-valores-padrão)

## Requisitos do enunciado

### Funcionais

| ID | Requisito | Origem | Como foi atendido |
|---|---|---|---|
| RF01 | O usuário envia um vídeo | p. 2 | Página com envio por botão ou arrastando, progresso e retomada automática |
| RF02 | O sistema extrai as imagens do vídeo e gera um `.zip` | p. 2 | Processador com ffmpeg: 1 imagem por segundo, em PNG |
| RF03 | O usuário baixa o `.zip` | p. 2 | Link temporário assinado ([ADR 0009](adr/0009-download-por-link-temporario.md)) |
| RF04 | Processar mais de um vídeo ao mesmo tempo | p. 3 | Dois processadores no Docker Compose; no Kubernetes, de 1 a 3, com escala automática ([ADR 0023](adr/0023-escala-automatica-com-keda.md)) |
| RF05 | Em picos, não perder nenhuma requisição | p. 3 | Fila durável, outbox, confirmações e novas tentativas ([ADR 0003](adr/0003-mensageria-sem-perda-de-pedidos.md), [ADR 0018](adr/0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md)), com teste de carga |
| RF06 | Proteção por usuário e senha | p. 3 | Cadastro e login, com token exigido em toda rota de vídeos ([ADR 0006](adr/0006-hash-de-senha-pbkdf2.md), [ADR 0007](adr/0007-token-jwt-ed25519.md), [ADR 0016](adr/0016-controles-de-seguranca.md)) |
| RF07 | Listagem de status dos vídeos de um usuário | p. 3 | Tela "Meus vídeos", atualizada sozinha ([ADR 0004](adr/0004-maquina-de-estados-e-idempotencia.md), [ADR 0011](adr/0011-atualizacao-da-lista-por-polling.md)) |
| RF08 | Em caso de erro, notificar o usuário | p. 3 | E-mail com o motivo e o link para enviar outro vídeo ([ADR 0010](adr/0010-notificacao-pedida-pelo-servico-de-videos.md)) |

### Técnicos

| ID | Requisito | Origem | Como foi atendido |
|---|---|---|---|
| RT01 | Persistir os dados | p. 3 | PostgreSQL, RabbitMQ e SeaweedFS com volumes ([ADR 0012](adr/0012-banco-por-servico-e-migracoes-sql.md), [ADR 0017](adr/0017-armazenamento-de-objetos-seaweedfs.md)) |
| RT02 | Arquitetura que permita escalar | p. 3 | Serviços sem estado, com réplicas no Kubernetes |
| RT03 | Projeto versionado no GitHub | p. 3 | Este repositório |
| RT04 | Testes que garantam a qualidade | p. 3 | Unitários, integração, ponta a ponta, carga e escala |
| RT05 | CI/CD da aplicação | p. 3 | GitHub Actions, com as imagens publicadas a cada merge na `main` |

### Conceitos do curso

| ID | Conceito | Origem | Onde está |
|---|---|---|---|
| RC01 | Desenho de arquitetura | p. 2 | [Arquitetura](arquitetura.md) e [ADRs](adr/README.md) |
| RC02 | Desenvolvimento de microsserviços | p. 2 | Quatro serviços em Go ([ADR 0001](adr/0001-microsservicos-em-go.md)) |
| RC03 | Qualidade de software | p. 2 | Clean Architecture, lint, testes e Sonar |
| RC04 | Mensageria | p. 2 | RabbitMQ com filas quorum ([eventos](eventos.md)) |
| RC05 | "E outros conceitos abordados" | p. 2 | API Gateway, outbox, idempotência, máquina de estados, mensagens mortas, escala automática e rastreamento |

### Entregáveis

| Entregável | Origem | Onde está |
|---|---|---|
| Documentação da arquitetura | p. 4 | [Arquitetura](arquitetura.md) e [ADRs](adr/README.md) |
| Script de criação do banco e dos outros recursos | p. 4 | [Banco de dados e scripts de criação](../README.md#banco-de-dados-e-scripts-de-criação) |
| Link do GitHub do projeto | p. 4 | https://github.com/mauriciogmathias/fiapx-processador-videos |
| Vídeo de apresentação, de até 10 minutos | p. 4 | Entregue à parte |

## Requisitos levantados pelo grupo

| ID | Requisito | Nasce de |
|---|---|---|
| RL01 | O usuário se cadastra na própria página, com nome de usuário, e-mail e senha, e já entra autenticado | RF06, RF08 |
| RL02 | O login usa nome de usuário e senha | RF06 |
| RL03 | Cada usuário só vê e só baixa os próprios vídeos | RF06, RF07 |
| RL04 | O usuário envia vários vídeos de uma vez, e cada um é processado de forma independente | RF04 |
| RL05 | O envio responde na hora, sem esperar o processamento | RF04, RF05 |
| RL06 | Cada vídeo tem um status visível: `RECEBIDO`, `PROCESSANDO`, `CONCLUIDO` ou `ERRO` | RF07 |
| RL07 | 1 imagem por segundo, em PNG, para `.mp4`, `.avi`, `.mov`, `.mkv`, `.wmv`, `.flv` e `.webm`, como no projeto base | RF02 |
| RL08 | Arquivo acima de 500 MB, de outro formato ou que não é vídeo é recusado no envio, com o motivo na tela | RF01, RF08 |
| RL09 | Uma falha temporária é tentada de novo antes de o vídeo ir para `ERRO` | RF05, RF08 |
| RL10 | O aviso de erro vai para o e-mail do cadastro | RF08 |
| RL11 | O número de processadores acompanha a demanda, sem intervenção | RF04, RT02 |
| RL12 | Métricas em painéis: vídeos por status, tempo de processamento, filas e erros | Stack recomendada (p. 3) |
| RL13 | O CI mostra a cobertura de testes de cada serviço | RT04, RT05 |
| RL14 | Vídeo com mais de 10 minutos termina em `ERRO`, com o motivo. O limite de tamanho sozinho não basta: um vídeo leve e longo geraria milhares de imagens | RF04, RF05, RT02 |
| RL15 | O vídeo original é apagado quando o processamento conclui. O zip e o vídeo com erro ficam 7 dias | RF03, RT01 |
| RL16 | O status nunca volta atrás, e a mensagem de erro é um texto do sistema, nunca a saída do ffmpeg | RF07, RF08 |
| RL17 | A página mostra o progresso de cada envio | RF01 |
| RL18 | Limite de tentativas de login e de senha nova por endereço IP | RF06 |
| RL19 | O usuário também recebe um e-mail quando o vídeo fica pronto | RF07, RF08 |
| RL20 | Quem esqueceu a senha cria outra por um link enviado ao e-mail, que vale 30 minutos e uma única vez | RF06 |
| RL21 | O caminho de cada vídeo pelos serviços aparece numa linha do tempo única | Stack recomendada (p. 3) |

## Limites e valores padrão

Os que têm uma variável podem mudar sem mexer no código. Acrescente a variável em `environment`, no serviço indicado do [`compose.yaml`](../compose.yaml), e rode `docker compose up --detach`. Por exemplo, para guardar os arquivos por 3 dias, `PRAZO_RETENCAO: 72h` no serviço `videos`. As durações usam `h`, `m` e `s`.

| Limite | Valor | Como mudar | Origem |
|---|---|---|---|
| Tamanho máximo do vídeo | 500 MB | `TAMANHO_MAXIMO_VIDEO_BYTES`, em `videos`. O nginx e a página também têm esse limite | RL08 |
| Duração máxima do vídeo | 10 minutos, ou 600 imagens | `DURACAO_MAXIMA_VIDEO`, em `processador`. O texto do erro cita os 10 minutos | RL14 |
| Tempo do zip e do vídeo com `ERRO` guardados | 7 dias | `PRAZO_RETENCAO`, em `videos` | RL15 |
| Intervalo da limpeza periódica | 1 hora | `INTERVALO_RETENCAO`, em `videos` | [ADR 0013](adr/0013-retencao-por-rotina-periodica.md) |
| Espera antes de apagar um arquivo sem registro | 1 hora | `MARGEM_OBJETOS_ORFAOS`, em `videos` | [ADR 0013](adr/0013-retencao-por-rotina-periodica.md) |
| Envios ao mesmo tempo, por réplica do serviço de vídeos | 4; os demais recebem `503` com `Retry-After` | `MAXIMO_ENVIOS_SIMULTANEOS`, em `videos` | RF05 |
| Tempo máximo do ffmpeg por vídeo | 5 minutos | `TEMPO_MAXIMO_FFMPEG`, em `processador`. Precisa ficar abaixo do tempo de consumo da fila | [ADR 0018](adr/0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md) |
| Validade do token de acesso | 60 minutos | `VALIDADE_TOKEN`, em `autenticacao` | [ADR 0007](adr/0007-token-jwt-ed25519.md) |
| Validade do link de senha nova | 30 minutos, mais que as novas tentativas do e-mail | `VALIDADE_LINK_SENHA`, em `autenticacao` | RL20 |
| Validade do link de download | 5 minutos | Fixo no código | [ADR 0009](adr/0009-download-por-link-temporario.md) |
| Tempo máximo de um envio ou de um download | 30 minutos. Um envio de 500 MB precisa de uns 2,3 Mbit/s | Fixo no código | RL08, RF05 |
| Repetições de um envio que caiu | 3 | Fixo na página | RF01, RF05 |
| Intervalo entre as atualizações da lista | 5 segundos | Fixo na página | [ADR 0011](adr/0011-atualizacao-da-lista-por-polling.md) |
| Tentativas de login e de senha nova por endereço IP | 10 por minuto, com folga de 20 seguidas | Configuração do nginx | RL18 |
| Novas tentativas das mensagens | Limite de entregas, espera e tempo de consumo de cada fila | [Regras das filas](eventos.md#topologia) | RL09 |

---

<kbd>[⬅ Voltar ao README](../README.md)</kbd>
