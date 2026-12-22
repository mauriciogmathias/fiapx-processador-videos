# Análise do Projeto — Hackathon FIAP X (POSTECH SOAT, Fase 5)

> **Fontes analisadas**
> - Especificação: `specs/POSTECH - SOAT - Fase 5 - Hacka.pdf` (5 páginas). **É a fonte da verdade.**
> - Projeto base indicado pelo PDF (p. 2, seção "PROJETO BASE"): `specs/projeto_base/projeto-fiapx/`.
>
> A pasta `specs/` é material da FIAP e **não é versionada** neste repositório. As referências a ela (páginas do PDF e linhas do `main.go`) servem para rastreabilidade.
>
> Em caso de divergência entre este documento e o PDF, vale o PDF.

---

## 0. Inventário do PDF (página por página)

| Página | Conteúdo |
|---|---|
| 1 | Capa (imagem decorativa com o logo "POS TECH"). Não tem texto de requisito. |
| 2 | Título "HACKATON – Sistema de Processamento de Vídeos – FIAP X"; seções **Introdução**, **PROJETO BASE** (link "Download do projeto base") e **DESAFIO**. |
| 3 | **REQUISITOS FUNCIONAIS** (Funcionalidades Essenciais), **REQUISITOS TÉCNICOS** (Arquitetura e Infraestrutura) e início da **STACK TECNOLÓGICA RECOMENDADA**. |
| 4 | Último item da stack (CI/CD), **ENTREGÁVEIS** (Documentação e Código) e **APRESENTAÇÃO**. |
| 5 | Contracapa (imagem decorativa com o logo "POS TECH"). Não tem texto de requisito. |

O PDF não tem tabelas, notas de rodapé nem anexos. As únicas imagens são a capa e a contracapa, ambas decorativas. O único destino de hiperlink (p. 2) é o projeto base no Google Drive, analisado na seção 1.2.

---

## 1. Resumo do projeto

### 1.1 Problema, objetivo e contexto de negócio (PDF p. 2)

- **Contexto:** a empresa **FIAP X** contratou o grupo para avançar um projeto de processamento de imagens. Numa rodada de investimentos, ela apresentou um projeto simples que **processa um vídeo e retorna as imagens dele em um arquivo .zip**.
- **Objetivo de negócio:** os investidores querem uma versão em que **possam enviar um vídeo e fazer download desse zip**.
- **Problema:** o projeto apresentado "está **sem nenhuma das boas práticas de arquitetura de software**" vistas no curso.
- **Desafio:** desenvolver a aplicação aplicando os conceitos do curso, entre eles **desenho de arquitetura**, **desenvolvimento de microsserviços**, **qualidade de software**, **mensageria** "e outros conceitos abordados".

### 1.2 O que o projeto base faz hoje

Monolito em **Go 1.21** com o framework **Gin** (`go.mod`), num único arquivo (`main.go`, 496 linhas), mais um `Dockerfile` que o próprio autor marca como "sem boas práticas – propositalmente!".

| Comportamento | Onde |
|---|---|
| Servidor HTTP na porta 8080 que entrega uma **página HTML** ("FIAP X – Processador de Vídeos") com formulário de upload e lista de arquivos processados. O cliente é um **navegador**. | `main.go:51-54`, `main.go:293-496` |
| `POST /upload` (multipart, campo `video`): valida **só a extensão** (`.mp4 .avi .mov .mkv .wmv .flv .webm`), salva em `uploads/` com prefixo de timestamp e **processa dentro da própria requisição HTTP**. | `main.go:75-124`, `main.go:281-291` |
| Processamento: chama o **ffmpeg** com `-vf fps=1` (**1 frame por segundo**), gera PNGs `frame_%04d.png` numa pasta temporária e compacta tudo em `outputs/frames_<timestamp>.zip` (Deflate). | `main.go:126-234` |
| Depois de um processamento bem-sucedido, **apaga o vídeo original**; o zip fica guardado sem prazo. | `main.go:119-121` |
| `GET /download/:filename`: devolve o zip como anexo. | `main.go:236-251` |
| `GET /api/status`: lista **todos** os zips da pasta `outputs/` (nome, tamanho, data, URL de download). | `main.go:253-279` |
| CORS liberado para qualquer origem (`*`). | `main.go:35-46` |
| Dockerfile: `golang:1.21-alpine` + ffmpeg, roda com `go run`, sem build multi-stage, como root. | `Dockerfile` |

### 1.3 Problemas do projeto base

Cada problema está ligado ao requisito do PDF que ele viola.

| Problema no projeto base | Requisito do PDF afetado |
|---|---|
| O Gin atende cada requisição em paralelo, então o projeto base **consegue** processar vários vídeos ao mesmo tempo, mas **sem limite e sem fila**: um pico dispara processos ffmpeg sem controle e pode derrubar a máquina. | "processar mais de um vídeo ao mesmo tempo", "em caso de picos, não deve perder uma requisição" (p. 3) |
| O processamento acontece dentro da requisição HTTP (a própria página avisa "pode levar alguns minutos", `main.go:392`), sem fila. Se o servidor cair ou reiniciar durante o processamento, **o pedido se perde**: o vídeo fica em `uploads/` e nada o retoma. Se a conexão do usuário cair, o ffmpeg continua (é chamado com `exec.Command`, sem vínculo com a requisição, `main.go:135`), mas o usuário perde a resposta; o zip só aparece na lista geral, sem ligação com quem o enviou. | "não deve perder uma requisição" (p. 3), mensageria (p. 2) |
| A pasta temporária e o nome do zip usam um timestamp com precisão de **segundos** (`main.go:94`, `main.go:129`, `main.go:160`). Em dois uploads no mesmo segundo, os dois ffmpeg gravam na **mesma pasta**, com `-y` e os mesmos nomes de arquivo. O primeiro a terminar apaga a pasta (`main.go:131`) e faz o outro falhar, e o zip do primeiro pode sair com **frames do vídeo de outro usuário**, porque o `filepath.Glob` (`main.go:150`) pega tudo o que está na pasta. É um vazamento de dados entre usuários. Mecanismo confirmado na leitura do código e reproduzido por um revisor independente. | "processar mais de um vídeo ao mesmo tempo" (RF04, p. 3); isolamento entre usuários (RL03) |
| O `zipWriter.Close()`, que grava o diretório central do zip, é chamado com `defer` e o erro dele é descartado (`main.go:195`). Se falhar (por exemplo, disco cheio), a função já devolveu sucesso e o usuário recebe "processamento concluído" com um **zip inválido**. | "qualidade de software" (p. 2) |
| Nenhuma autenticação. `/uploads` e `/outputs` são servidos como arquivos estáticos públicos (`main.go:48-49`). | "protegido por usuário e senha" (p. 3) |
| `/api/status` lista os arquivos de todo mundo, sem noção de usuário, e só mostra os **concluídos**: não existe status "em processamento" nem "erro". | "listagem de status dos vídeos de um usuário" (p. 3) |
| Erros só voltam na resposta HTTP. Ninguém é avisado depois. | "em caso de erro, um usuário pode ser notificado" (p. 3) |
| Nenhum banco de dados: o "estado" é a listagem de arquivos no disco. | "o sistema deve persistir os dados" (p. 3) |
| Estado em disco local: não dá para rodar mais de uma instância. | "arquitetura que o permita ser escalado" (p. 3) |
| Nenhum teste automatizado. | "testes que garantam a sua qualidade" (p. 3) |
| Nenhum pipeline. | "CI/CD da aplicação" (p. 3) |
| Monolito de um arquivo só, com HTML embutido em string. | "desenho de arquitetura", "microsserviços" (p. 2) |
| Servidor iniciado com `r.Run` (`main.go:65`), sem timeouts de leitura e escrita: conexões lentas seguram recursos durante um pico. | "não deve perder uma requisição" (p. 3) |
| Outros problemas de qualidade: erro do `os.MkdirAll` ignorado; saída bruta do ffmpeg devolvida ao cliente (`main.go:146`) e injetada na página com `innerHTML` (`main.go:437`, `main.go:448`); vídeo não é apagado quando o processamento falha; validação só pela extensão; nenhum limite de tamanho de upload; **três critérios diferentes de formato** (a página aceita `video/*` em `main.go:386`, a mensagem lista 4 formatos em `main.go:89` e a validação aceita 7 em `main.go:283`); código morto (o tipo `VideoRequest`, `main.go:17-20`, nunca é usado, e a página ignora os campos `images` e `frame_count` da resposta); a partir de 9.999 frames (cerca de 2h46min de vídeo) os nomes passam a ter 5 dígitos e a ordem alfabética do `Glob` embaralha a sequência no zip; `Content-Disposition` sem aspas no nome do arquivo (`main.go:247`); Gin em modo debug. | "qualidade de software" (p. 2) |
| Dockerfile: `COPY . .` sem `.dockerignore` (leva `uploads/`, `outputs/` e `temp/` para a imagem); `go mod tidy` durante o build (depende de rede e pode alterar o `go.mod` dentro da imagem); `go run` compila a cada inicialização; container como root. | "qualidade de software" (p. 2) |

### 1.4 Regra de negócio central a preservar

O que os investidores aprovaram deve ser mantido: **receber um vídeo, extrair 1 frame por segundo em PNG com o ffmpeg, empacotar os frames num .zip e permitir o download.** Os parâmetros (1 frame/s, PNG, extensões aceitas) vêm do projeto base, e não do PDF. A decisão de mantê-los está no requisito levantado RL07 (seção 8.1).

---

## 2. Requisitos funcionais

| ID | Requisito | Origem |
|---|---|---|
| RF01 | O usuário pode **enviar um vídeo** para processamento. | p. 2, Introdução |
| RF02 | O sistema **extrai as imagens do vídeo e gera um .zip**. | p. 2, Introdução |
| RF03 | O usuário pode **fazer download do .zip**. | p. 2, Introdução |
| RF04 | O sistema deve **processar mais de um vídeo ao mesmo tempo**. | p. 3, Funcionalidades Essenciais |
| RF05 | Em caso de **picos**, o sistema **não deve perder uma requisição**. | p. 3, Funcionalidades Essenciais |
| RF06 | O sistema deve ser **protegido por usuário e senha**. | p. 3, Funcionalidades Essenciais |
| RF07 | O fluxo deve ter uma **listagem de status dos vídeos de um usuário**. | p. 3, Funcionalidades Essenciais |
| RF08 | Em caso de **erro**, o usuário **pode ser notificado** (e-mail ou outro meio). | p. 3, Funcionalidades Essenciais |

Observações:
- RF01 a RF03 vêm da narrativa da Introdução (o que os investidores querem), e não da lista de "Funcionalidades Essenciais". São requisitos derivados do objetivo de negócio.
- O PDF apresenta esta lista como "**alguns** dos pré-requisitos esperados", para ajudar o grupo "nesta etapa de **levantamento de requisitos**" (p. 3). Ou seja, a lista não é exaustiva, e o próprio PDF espera que o grupo complete os requisitos. Os requisitos levantados pelo grupo estão na seção 8.1 (RL01 a RL19), separados destes e sempre ligados a um requisito do PDF.
- RF05 exige que o recebimento do vídeo seja desacoplado do processamento por uma **fila durável**, e que nenhum passo entre "upload aceito" e "processamento concluído" possa perder o pedido (veja a seção 9.2).
- RF07 diz "listagem de **status**". Os vídeos precisam de um ciclo de vida visível, e não só da lista dos prontos.
- RF08 fala só de **erro**. O PDF não pede notificação de sucesso; ela entrou como requisito levantado (RL19).

---

## 3. Requisitos técnicos e não funcionais

### 3.1 Obrigatórios (p. 3, "REQUISITOS TÉCNICOS – Arquitetura e Infraestrutura")

| ID | Requisito |
|---|---|
| RT01 | O sistema deve **persistir os dados**. |
| RT02 | O sistema deve estar em uma **arquitetura que permita escalar**. |
| RT03 | O projeto deve ser **versionado no GitHub**. |
| RT04 | O projeto deve ter **testes que garantam a sua qualidade**. |
| RT05 | **CI/CD** da aplicação. |

### 3.2 Conceitos que o desafio pede para aplicar (p. 2, "DESAFIO")

| ID | Conceito |
|---|---|
| RC01 | Desenho de arquitetura |
| RC02 | Desenvolvimento de **microsserviços** |
| RC03 | Qualidade de software |
| RC04 | **Mensageria** |
| RC05 | "E outros conceitos abordados" (não detalhado) |

### 3.3 Stack recomendada (p. 3-4)

O título da seção é "STACK TECNOLÓGICA **RECOMENDADA**", e cada item admite alternativas, com redações diferentes. Containers é o único item que não oferece alternativa ao Docker: a escolha é só entre Kubernetes e Compose.

| Categoria | Texto do PDF (literal) | Escolha do grupo |
|---|---|---|
| Containers | "Docker + Kubernetes ou Docker Compose." | Docker + Docker Compose (desenvolvimento) + Kubernetes local com kind (demonstração) |
| Mensageria | "RabbitMQ, Apache Kafka ou similar." | RabbitMQ |
| Banco de dados | "PostgreSQL + Redis (cache) (ou um outro de preferência do grupo)." | PostgreSQL + Redis |
| Monitoramento | "Prometheus + Grafana, ELK Stack ou algo de preferência do grupo." | Prometheus + Grafana |
| CI/CD | "GitHub Actions (ou algo de preferência do grupo)." | GitHub Actions |

### 3.4 Linguagem e interface

O PDF não define linguagem, framework nem interface. Ele descreve essencialmente um **sistema de back-end**: microsserviços, fila, banco, processamento com ffmpeg, escala e notificação. A única exigência de interface é que o usuário consiga enviar o vídeo, ver o status e baixar o zip.

- **Back-end: Go** (versão estável mais recente, 1.27). Continua a linguagem do projeto base e deixa clara a evolução do protótipo. A biblioteca padrão cobre HTTP (com rotas por método e parâmetro desde o Go 1.22, dispensando o Gin), zip, execução do ffmpeg, hash de senha (`crypto/pbkdf2`, desde o Go 1.24), UUID (pacote `uuid`, novo no Go 1.27), assinatura de tokens, SMTP e testes.
- **Interface: página web simples** (HTML, CSS e JavaScript puros, sem frameworks), servida pelo proxy reverso e consumindo a API. Mesmo formato que os investidores já viram no projeto base.
- O uso de Flutter foi avaliado e descartado: ele só substituiria a página HTML, aumentaria o trabalho com uma segunda linguagem e não contribuiria para nenhum requisito do PDF.

---

## 4. Plataforma e hospedagem

### 4.1 Plataforma

**O PDF não diz explicitamente.** Não há menção a Android, iOS, navegador, desktop, lojas nem responsividade.

**Indícios:**

| Indício | Fonte | Aponta para |
|---|---|---|
| Os investidores querem "**enviar um vídeo e fazer download deste zip**". Baixar um .zip é uma ação típica de navegador ou desktop. | PDF p. 2 | Web |
| O projeto base, "utilizado na apresentação para os investidores", é uma **página web** acessada em `http://localhost:8080`, com `<input type="file">`, `fetch` e link de download. | `main.go:62-63`, `main.go:293-496` | **Web** |
| A página tem `<meta name="viewport" content="width=device-width">`, pensada para telas menores também. | `main.go:299` | Web responsiva |
| Não há menção a lojas, APK, dispositivos, câmera nem notificação push. | PDF inteiro | Não mobile |

**Decisão: aplicação web, acessada pelo navegador, com layout responsivo.**

### 4.2 Hospedagem

O PDF **não exige** hospedagem pública nem link no ar. Ele recomenda containers (Docker + Kubernetes **ou** Docker Compose) e pede um vídeo mostrando "o projeto funcionando".

**Decisão:**
- **Docker Compose** para o desenvolvimento do dia a dia: cada integrante sobe o sistema inteiro com um comando, sem cluster.
- **Kubernetes local com kind** para a demonstração e a entrega, com escala automática do processador de vídeos.
- **Sem nuvem.** Custo zero e o avaliador reproduz tudo localmente.

### 4.3 Back-end, banco e integrações exigidos

| Necessidade | Origem | Onde roda |
|---|---|---|
| API autenticada para cadastro, login, upload, status e download | RF01, RF03, RF06, RF07 | Containers (Compose / kind) |
| Processamento assíncrono com ffmpeg, escalável | RF02, RF04, RT02 | Containers, N réplicas |
| Mensageria | RF05, RC04 | RabbitMQ em container |
| Banco persistente e script de criação | RT01, entregável | PostgreSQL em container, com volume persistente |
| Cache | Stack recomendada | Redis em container |
| Notificação por e-mail: erro, vídeo pronto e senha nova | RF08, RL19, RL20 | Serviço próprio + Mailpit (servidor SMTP de teste) em container |
| Armazenamento de vídeos e zips compartilhado entre réplicas | Consequência de RT02 (não está escrito no PDF) | Armazenamento de objetos compatível com S3 (SeaweedFS) em container, com volume persistente |
| Monitoramento | Stack recomendada | Prometheus + Grafana em containers |

### 4.4 Prova de entrega exigida (p. 4)

- **Documentação da arquitetura** proposta.
- **Script de criação do banco de dados** ou de outros recursos usados.
- **Link do GitHub** do(s) projeto(s). O repositório será **público**, para que os avaliadores possam abri-lo.
- **Vídeo de no máximo 10 minutos** com a documentação, a arquitetura escolhida e o projeto funcionando.
- O PDF **não** exige a aplicação no ar.

---

## 5. Entregáveis (p. 4)

| Entregável | Formato no PDF | Como será entregue |
|---|---|---|
| Documentação da arquitetura | Não especificado | Markdown em `docs/` com diagramas em Mermaid (C4: contexto, containers e componentes; sequência dos fluxos principais) e registros de decisão (ADRs) |
| Script de criação do banco e de outros recursos | "Script" | `infra/banco_de_dados/` (SQL), arquivo de definições do RabbitMQ (exchanges e filas), criação do bucket no armazenamento de objetos, `compose.yaml` e manifestos Kubernetes |
| Link do GitHub | Link | Repositório público com README explicando como executar |
| Vídeo de apresentação | Até **10 minutos** | Roteiro em `docs/`, com o tempo distribuído por bloco (seção 10.6) |

---

## 6. Critérios de avaliação, prazos, restrições e equipe

- **Critérios de avaliação:** o PDF **não traz**. A referência são os conceitos do DESAFIO (p. 2), os requisitos (p. 3), a stack recomendada (p. 3-4) e os entregáveis e a apresentação (p. 4).
- **Prazo:** o PDF **não informa**. Segundo o grupo, a entrega é em **22/01/2027** (sexta-feira), 39 dias corridos a partir de 14/12/2026, com Natal e Ano-Novo no meio.
- **Restrições explícitas:** vídeo de **no máximo 10 minutos** (p. 4); versionamento no **GitHub** (p. 3).
- **Equipe:** o PDF fala em "grupo". Segundo o grupo, são **5 pessoas**.

---

## 7. Pontos ambíguos do PDF e como foram resolvidos

As resoluções que viraram requisito ou decisão técnica estão detalhadas na seção 8.

| # | Ponto ambíguo | Resolução |
|---|---|---|
| 1 | Linguagem e interface não definidas | Back-end em Go; interface web simples (seção 3.4) |
| 2 | Plataforma não definida | Web, responsiva (seção 4.1) |
| 3 | Containers: Kubernetes ou Compose (p. 3) | Os dois: Compose para desenvolvimento, kind para demonstração (seção 4.2) |
| 4 | "Processar mais de um vídeo ao mesmo tempo" (p. 3): paralelismo do sistema e/ou envio de vários arquivos | Os dois: processadores em paralelo **e** seleção de vários arquivos na tela, cada um virando um processamento separado (RL04) |
| 5 | "Protegido por usuário e senha" (p. 3): como as contas são criadas e qual é o identificador | Cadastro pela própria tela (nome de usuário, e-mail e senha); **login por nome de usuário e senha** (RL01, RL02). É uma interpretação: no PDF, "usuário" pode significar a conta, e não um campo "nome de usuário". Foi escolhida por ser a leitura mais próxima do texto. O e-mail serve só para a notificação |
| 5a | "Em caso de erro, um usuário **pode** ser notificado" (p. 3): o "pode" admite a leitura de que a notificação é opcional | Tratada como **obrigatória**, por ser a leitura mais segura |
| 6 | "E-mail ou outro meio" (p. 3) | E-mail via SMTP (RL10). Na demonstração, o Mailpit captura e exibe os e-mails. Para usar um SMTP real ou o Ethereal, basta trocar as variáveis de ambiente, desde que o cliente SMTP do serviço suporte autenticação e TLS (requisito de implementação) |
| 7 | Parâmetros do processamento não estão no PDF | Mantidos do projeto base: 1 frame/s, PNG, extensões `.mp4 .avi .mov .mkv .wmv .flv .webm` (RL07) |
| 8 | Limites não estão no PDF | 500 MB por vídeo (RL08) e 10 minutos de duração máxima (RL14), ambos configuráveis |
| 9 | Redis e monitoramento são só "recomendados" | Incluídos, na faixa "desejável" da linha de corte (seção 10.5) |
| 10 | Escopo do CD (p. 3) | CI a cada push e PR (lint, testes com cobertura, build); entrega contínua dos artefatos: as imagens são publicadas no GitHub Container Registry a cada merge na `main`; o deploy no kind é feito por comando documentado (ou seja, não é deploy contínuo) |
| 11 | Um ou vários repositórios ("do(s) projeto(s)", p. 4) | Um repositório (monorepo), público, `fiapx-processador-videos` |
| 12 | Material da FIAP no repositório | `specs/` fica fora do repositório |
| 13 | "E outros conceitos abordados" (p. 2) | Sem definição no PDF. Conceitos aplicados por necessidade dos requisitos: Clean Architecture, API Gateway, padrão outbox, idempotência, máquina de estados, fila de mensagens mortas, escala automática |

---

## 8. Requisitos levantados pelo grupo e decisões de projeto

O PDF pede que o grupo faça o levantamento de requisitos a partir de "alguns dos pré-requisitos esperados" (p. 3). Esta seção registra esse levantamento. **Nada aqui está escrito no PDF:** cada item é um complemento do grupo, aprovado e ligado ao requisito do PDF de onde nasceu. As resoluções da seção 7 estão incorporadas aqui.

### 8.1 Requisitos levantados

Dizem **o que** o sistema faz, além do que está escrito no PDF.

| ID | Requisito levantado | Origem no PDF |
|---|---|---|
| RL01 | O usuário se cadastra pela própria tela, informando nome de usuário, e-mail e senha. Nome de usuário e e-mail são únicos. | RF06 (p. 3); o e-mail atende RF08 (p. 3) |
| RL02 | O login é feito com **nome de usuário e senha**. | RF06 (p. 3) |
| RL03 | Cada usuário só vê e só baixa os próprios vídeos. | RF06, RF07 (p. 3) |
| RL04 | O usuário pode selecionar e enviar **vários vídeos de uma vez**; cada um vira um processamento independente. | RF04 (p. 3) |
| RL05 | O envio responde imediatamente, sem esperar o processamento terminar. | RF04, RF05 (p. 3) |
| RL06 | Cada vídeo tem um status visível: `RECEBIDO → PROCESSANDO → CONCLUIDO` ou `ERRO`. | RF07 (p. 3) |
| RL07 | O processamento extrai **1 frame por segundo em PNG** e aceita `.mp4 .avi .mov .mkv .wmv .flv .webm`, como no projeto base. | RF02 (p. 2) e projeto base |
| RL08 | Vídeos acima de **500 MB** (valor configurável) ou com extensão não aceita são **recusados no envio**, com a mensagem de erro na própria tela. Vídeos aceitos que se revelem ilegíveis no processamento vão para `ERRO`, e o usuário é notificado por e-mail. | RF01, RF08 (p. 2-3) |
| RL09 | Falhas temporárias são tentadas de novo automaticamente antes de o vídeo ir para `ERRO`. | RF05, RF08 (p. 3) |
| RL10 | A notificação de erro é enviada por **e-mail** para o endereço do cadastro. | RF08 (p. 3) |
| RL11 | O número de processadores aumenta e diminui automaticamente conforme a demanda. | RF04, RT02 (p. 3) |
| RL12 | O sistema expõe métricas (vídeos por status, tempo de processamento, tamanho da fila, erros) em painéis. | Stack recomendada (p. 3) |
| RL13 | O CI mostra a cobertura de testes de cada serviço. | RT04, RT05 (p. 3) |
| RL14 | Vídeos acima de uma **duração máxima** (10 minutos, ou seja, até 600 frames, valor configurável aprovado em 14/12/2026) são recusados. A duração é verificada com o `ffprobe`. O limite de 500 MB sozinho não limita o trabalho: um vídeo pequeno e longo gera milhares de PNGs. | RF04, RF05, RT02 (p. 3) |
| RL15 | **Retenção:** o vídeo original é apagado quando o status chega a `CONCLUIDO`, como no projeto base. O zip, e o vídeo original quando o status é `ERRO`, ficam guardados por um prazo configurável (7 dias, aprovado em 14/12/2026) e depois são apagados. | RF03 (p. 2), RT01 (p. 3), projeto base (`main.go:119-121`) |
| RL16 | O status de um vídeo **nunca regride**: `CONCLUIDO` e `ERRO` são finais. A mensagem de erro mostrada ao usuário é um texto do sistema, nunca a saída do ffmpeg. | RF07, RF08 (p. 3); corrige `main.go:146`, `main.go:437` e `main.go:448` |
| RL17 | A página mostra o **progresso do envio** de cada vídeo. Sem isso, o usuário acha que travou e reenvia, gerando duplicatas. | RF01 (p. 2), RL04 |
| RL18 | Limite de tentativas de login por IP, contra ataque de força bruta, aplicado no nginx (`limit_req`), sem código. Passou de desejável a obrigatório em 14/12/2026, por custar uma linha de configuração. | RF06 (p. 3) |
| RL19 | O dono também recebe um **e-mail quando o vídeo fica pronto**, com a quantidade de imagens e a data até quando pode baixar o zip. É um e-mail por vídeo. Levantado e aprovado em 22/12/2026: o processamento é assíncrono, e sem o aviso o usuário precisaria voltar à página só para conferir. | Complementa RF07 e RF08 (p. 3); o PDF só pede o aviso de erro |
| RL20 | Quem esqueceu a senha **cria uma nova por um link enviado ao e-mail do cadastro**. O link vale 30 minutos, funciona uma vez, e pedir outro cancela o anterior; a resposta não revela se existe conta com o e-mail. Levantado e aprovado em 22/12/2026: com o acesso protegido por senha, sem isso quem a esquece perde os vídeos, e nem consegue se cadastrar de novo com o mesmo e-mail (RL01). | Complementa RF06 (p. 3); o PDF não fala de recuperação de senha |

### 8.2 Decisões técnicas aprovadas

Dizem **como** os requisitos (do PDF e levantados) são atendidos.

**Fluxo e confiabilidade (RF05)**

| Decisão | Atende |
|---|---|
| Upload grava o vídeo e o registro, responde `202 Accepted` e o processamento acontece depois, pela fila | RF04, RF05, RL05 |
| Proteções antes do `202`: envio do vídeo ao armazenamento de objetos em streaming (sem carregar o arquivo inteiro na memória); limite de tamanho também no proxy; timeouts no servidor HTTP; resposta `503` com `Retry-After` quando saturado, e a página reenvia; limpeza periódica de objetos órfãos (o envio ao armazenamento deu certo, mas a transação no banco falhou) | RF05 |
| **Padrão outbox** no serviço de vídeos: o evento é gravado no banco na mesma transação do registro do vídeo e publicado depois, com **confirmação de publicação** do RabbitMQ | RF05 (fecha a janela entre gravar e publicar) |
| O processador, que não tem banco nem outbox, publica os eventos com confirmação de publicação e só depois confirma (*accept*) a mensagem de entrada. Se a publicação falhar, devolve a mensagem **marcando falha**, o que conta para o limite de entregas; nunca devolve sem marcar, porque essa devolução não conta e poderia repetir para sempre (o reprocessamento é seguro por idempotência) (ADR 0018) | RF05 |
| **Filas quorum** com limite de entregas e fila de mensagens mortas (DLX), com as regras em *policies*, que mudam sem apagar a fila. Protegem contra um vídeo que derruba o processador (por exemplo, por falta de memória) e voltaria para a fila sem fim. Validado com teste em 14/12/2026 (ADR 0018): a queda do consumidor conta para o limite de entregas, assim como a falha marcada. A fila de mensagens mortas do serviço de vídeos usa limite 7, porque herda a contagem da fila de origem, e a de eventos de status usa limite 10, para um banco fora do ar por até cerca de 27 min não deixar o vídeo preso em `PROCESSANDO`; a de pedidos de notificação também usa 10, para o e-mail não se perder com o SMTP fora do ar pelo mesmo tempo | RF05, RF08, RL09 |
| **Mensagens mortas viram `ERRO`:** o exchange de mensagens mortas entrega uma cópia ao serviço de vídeos, que marca o vídeo como `ERRO` e pede a notificação, e guarda outra numa fila para inspeção. Sem isso, um vídeo que derruba o processador repetidamente ficaria preso em `PROCESSANDO`, sem aviso ao usuário (aprovado em 14/12/2026) | RF05, RF08, RL16 |
| **Tempo máximo do ffmpeg (3 min) menor que o tempo de consumo da fila do processador (10 min):** com 1 CPU, o ffmpeg levou 40 s num vídeo de 10 min em 1080p (com o processador pronto, o ciclo completo de outro vídeo do mesmo tamanho, com download, ffprobe, ffmpeg, zip e envio, levou 97 s), e um vídeo que trave o ffmpeg chega a `ERRO` em cerca de 15 min. Além disso, o estouro do tempo de consumo do broker não conta para o limite de entregas, então o próprio processador interrompe o ffmpeg e devolve a mensagem marcando falha. O processador também trata o cancelamento do consumidor pelo broker (ADR 0018) | RF05, RL14 |
| Novas tentativas com **espera embutida das filas quorum** (*delayed retry*, RabbitMQ 4.3 ou superior): a mensagem devolvida com falha espera 30 s × número de falhas antes da reentrega (30 s, 60 s, 90 s); esgotado o limite de entregas, vai para as mensagens mortas e o vídeo vai para `ERRO`. Substitui as filas de nova tentativa com TTL (ADR 0018). Falhas permanentes (vídeo ilegível) não são repetidas | RL09 |
| Fila durável, mensagens persistentes, confirmação manual (*accept*) só ao fim do processamento, processador consumindo uma mensagem por vez | RF05 |
| **Máquina de estados** no domínio do serviço de vídeos: só transições para a frente (`RECEBIDO → PROCESSANDO → CONCLUIDO \| ERRO`). Os eventos levam o número da tentativa, e um evento atrasado é descartado. Idempotência não resolve ordem. A máquina aceita pular o `PROCESSANDO` (`RECEBIDO` direto para `CONCLUIDO` ou `ERRO`) quando esse evento chega depois do resultado, para o vídeo nunca ficar preso (aprovado em 14/12/2026) | RF05, RF07, RL06, RL16 |
| **Idempotência por serviço:** o serviço de vídeos ignora transições repetidas; o serviço de notificação registra as notificações enviadas numa tabela própria, para não mandar e-mail duplicado; o processador, se o zip daquele vídeo já existe no armazenamento de objetos, só republica o evento | RF05, RF08, RC02 |
| **Falha no envio do e-mail:** o pedido de notificação volta para nova tentativa pela mesma espera embutida. A garantia é "pelo menos uma vez": se o serviço cair entre enviar e registrar, o e-mail pode sair duas vezes, o que é aceitável para uma notificação (aprovado em 14/12/2026) | RF05, RF08 |
| **Desligamento gracioso** do processador: no SIGTERM, para de consumir e termina o vídeo atual ou devolve a mensagem; `terminationGracePeriodSeconds` compatível no Kubernetes. Pré-requisito da escala automática | RF05, RL11 |
| **Volumes persistentes** para PostgreSQL, RabbitMQ e o armazenamento de objetos: volumes nomeados no Compose e PVC no kind | RT01, RF05 |

**Domínio, segurança e dados**

| Decisão | Atende |
|---|---|
| Identificador **UUID v7** por vídeo (pacote `uuid` da biblioteca padrão do Go 1.27; ordenado pelo tempo, melhor para os índices do PostgreSQL), no lugar de timestamp | RF04 (corrige a colisão do projeto base) |
| Senha com **PBKDF2-HMAC-SHA256** (`crypto/pbkdf2`, biblioteca padrão), 600.000 iterações (recomendação da OWASP), salt aleatório de 16 bytes por usuário, comparação em tempo constante (`crypto/subtle`). O algoritmo, as iterações e o salt são gravados junto com o hash, para permitir trocar de algoritmo no futuro sem invalidar as senhas | RF06, RL02 |
| **Token JWT assinado com Ed25519** (`crypto/ed25519`, biblioteca padrão) (DP03): só o serviço de autenticação tem a chave privada; os demais validam com a chave pública e não conseguem emitir tokens. O validador aceita **somente** o algoritmo `Ed25519` (identificador da RFC 9864, que tornou `EdDSA` obsoleto; ADR 0019), ignorando o que o cabeçalho do token declarar (protege contra troca de algoritmo e `alg: none`). Validade de 60 minutos, configurável, sem refresh token. Claims: identificador do usuário, nome de usuário e e-mail. Chave privada em Secret; chave pública distribuída por configuração. Limitação aceita: o token não pode ser revogado antes de expirar | RF06, RL02, RL03 |
| **Download por link temporário** (DP02): a página pede o link com o token; o serviço de vídeos confere se o vídeo é do usuário e está `CONCLUIDO` e devolve uma URL com um token de download (HMAC, biblioteca padrão) válido por poucos minutos e só para aquele vídeo; o navegador abre a URL e o serviço transmite o zip do armazenamento de objetos em streaming. O armazenamento de objetos não fica exposto ao navegador | RF03, RL03 |
| Cabeçalho `Content-Security-Policy` restritivo servido pelo nginx, reduzindo o risco de roubo do token guardado no navegador | RF06, RC03 |
| Cadastro **aberto** e e-mail **não verificado**: qualquer pessoa cria conta, e os e-mails de aviso podem ir para um endereço de terceiro. Decisão consciente, aceitável para a demonstração | RF06, RL01 |
| **Controles de segurança, versão enxuta** (aprovada em 14/12/2026, detalhes no ADR 0016): validação completa do token (`alg`, assinatura, `exp`, `iss`, `aud`, `sub`); rotas protegidas por padrão, com exceções explícitas; usuário sempre vindo do token; métricas e saúde fora do nginx; SQL com parâmetros; limites e validação das entradas (senha de 8 a 128 caracteres); nome do arquivo nunca usado como caminho e limpo no `Content-Disposition` (corrige `main.go:247`); logs sem senha nem token; cabeçalhos de segurança no nginx e sem CORS (corrige `main.go:35-46`); ffmpeg sem shell, com tempo máximo e lista de formatos permitidos no `ffprobe`; credenciais próprias para os serviços de infraestrutura e só o nginx e os painéis expostos, em `127.0.0.1` | RF06, RL03, RC03 |
| Token guardado pela página no **`sessionStorage`**: sobrevive ao recarregar e some ao fechar a aba | RF06 |
| **Só HTTP em `localhost`**, documentado como limitação: o tráfego não sai da máquina, e um ambiente real usaria TLS no nginx | RF06 |
| Status persistido no PostgreSQL, com cache da listagem no Redis. O cache é opcional: se o Redis cair, o serviço consulta direto o PostgreSQL. A invalidação sobe uma versão por usuário em vez de apagar a chave, para uma consulta simultânea a uma mudança não deixar a listagem antiga no cache (aprovado em 21/12/2026; detalhes no modelo de dados) | RF07, RT01, RL06 |
| **Armazenamento de objetos com SeaweedFS**, acessado só pela API S3, no lugar do disco local. Substitui o MinIO, cujo repositório foi arquivado e não é mais mantido (ADR 0017) | RT02 |
| **O serviço de vídeos pede a notificação** (DP01): o e-mail vem do token no envio e fica gravado com o vídeo. Quando a máquina de estados **confirma** a transição final, para `CONCLUIDO` ou `ERRO`, o serviço publica, pela outbox, um evento próprio de notificação com o e-mail e o resultado (quantidade de frames e prazo do zip, ou uma mensagem amigável). O serviço de notificação consome esse evento e envia o e-mail via SMTP (Mailpit na demonstração). O processador não recebe dados do usuário, e eventos duplicados ou atrasados não geram e-mail | RF08, RL10, RL16, RL19 |
| **Senha nova por link** (aprovada em 22/12/2026, ADR 0020): código aleatório de 26 caracteres, do qual o banco guarda só o hash SHA-256; o código vai depois do `#` do endereço, que o navegador não envia ao servidor; a troca da senha e o consumo do link são um único comando SQL. A autenticação publica o pedido do e-mail direto na fila, com confirmação do broker e uma conexão por pedido: sem o RabbitMQ, só essa rota falha (`503`). Limitações aceitas: o e-mail do cadastro não é verificado, e uma sessão já aberta vale até o token expirar (60 min). Pendente para a etapa do nginx: limite de pedidos por IP nas duas rotas, junto com o RL18 | RF06, RL20 |
| Banco por serviço (schemas separados), com **um usuário de banco por serviço, com permissão só no próprio schema**: a regra "serviços não acessam o banco uns dos outros" é garantida pelo banco | RC02 |
| **Migrações em SQL puro** (DP06): arquivos numerados por serviço, só para a frente, aplicados na inicialização do serviço por uma rotina própria em Go com tabela de controle e *advisory lock* do PostgreSQL (evita que várias réplicas apliquem a mesma migração ao mesmo tempo). Os arquivos formam o entregável "script de criação do banco" | RT01, entregável (p. 4) |
| **Vídeo original apagado pelo serviço de vídeos** ao confirmar o `CONCLUIDO`; se não conseguir na hora, a rotina de retenção tenta de novo (aprovado em 14/12/2026) | RL15 |
| **Retenção** (DP09): rotina periódica no serviço de vídeos, com *advisory lock*, que apaga do armazenamento de objetos os arquivos vencidos, os vídeos originais que ficaram para trás e os objetos órfãos (estes só depois de uma margem de segurança, para não atingir um envio em andamento), e registra a expiração. Ao expirar um vídeo com `ERRO`, apaga também a chave fixa `zips/<idVideo>.zip`, porque o processador pode ter gravado o zip sem o resultado chegar ao serviço de vídeos (publicação esgotada ou evento atrasado); apagar um objeto inexistente não falha (aprovado em 20/12/2026). O status continua `CONCLUIDO` ou `ERRO` (o ciclo de vida do RL06 não muda); o download de um zip expirado responde `410 Gone` com mensagem clara | RL15 |
| **Atualização da lista por polling** (DP04): a página consulta a lista a cada 5 segundos (configurável) só enquanto houver vídeo em `RECEBIDO` ou `PROCESSANDO`, para quando todos estão em status final e pausa com a aba oculta. Sem código extra no servidor e compatível com várias réplicas | RF07, RL06 |
| Validação no upload pela extensão, pelo tamanho e pela assinatura do arquivo; o processador confirma com o `ffprobe` (parte do ffmpeg) que o arquivo é um vídeo legível e dentro da duração máxima | RL08, RL14, RC03 (corrige o projeto base, que só olha a extensão) |
| PNGs gravados no zip **sem recompressão** (`zip.Store`): o PNG já é comprimido, então Deflate só gasta CPU | RF02, RC03 |

**Escala, qualidade e entrega**

| Decisão | Atende |
|---|---|
| Processador sem estado, várias réplicas, escala automática no Kubernetes (mecanismo: decisão pendente DP08) | RF04, RT02, RL11 |
| Serviços de API com mais de uma réplica atrás do proxy reverso | RF05, RT02 |
| **Proxy reverso nginx** (DP05), imagem oficial com versão fixada: serve a página web, encaminha as rotas aos serviços, aplica timeouts e o limite de tamanho (`client_max_body_size` um pouco acima de 500 MB, porque o padrão é 1 MB) e **desliga o buffering na rota de upload** (`proxy_request_buffering off`; pelo padrão, o nginx gravaria o arquivo inteiro em disco antes de repassar). No Kubernetes, roda como um Deployment comum: o controlador ingress-nginx foi aposentado pelo projeto (sem correções desde março de 2026). Como o nginx gratuito não valida JWT, cada serviço valida o próprio token | RF05, RT02, RL08 |
| **Lint com golangci-lint** (DP07), versão fixada (v2.16.0, com suporte ao Go 1.27), só com `errcheck`, `unused`, `staticcheck`, `govet` e `ineffassign`: liga às ferramentas as regras de não ignorar erros, não deixar código morto e não usar APIs depreciadas. Ferramenta de CI, fora do código e do `go.mod` | RT04, RC03 |
| Métricas expostas por cada serviço, coletadas pelo Prometheus e exibidas no Grafana | RL12 |
| Clean Architecture em cada serviço, testes unitários de domínio e casos de uso, testes de integração dos adaptadores, teste de carga | RC01, RC03, RT04 |
| Cobertura medida com `go test -cover` (biblioteca padrão) e exibida no resumo do pipeline | RL13 |
| CI desde a primeira etapa: `gofmt`, `go vet` e `go test -cover` a cada push e PR | RT04, RT05 |
| **Fluxo de branches:** `main` e `develop` permanentes, sem commits diretos. O trabalho é feito em branches `<tipo>/<descricao>` criadas a partir da `develop`, que voltam a ela por PR; a `develop` chega à `main` por PR. Detalhes no `CONTRIBUTING.md` | RT03, RT05, RC03 |
| Entrega contínua das imagens no GitHub Container Registry a cada merge na `main`, com **imagens multi-arquitetura** (`linux/amd64` e `linux/arm64`, com `docker buildx`), porque o desenvolvimento é em Mac arm64 e o avaliador pode usar qualquer uma das duas. Conferir que os pacotes publicados no GHCR estão **públicos** (podem nascer privados mesmo com o repositório público) | RT05, entregáveis |
| Deploy no kind por comando documentado | RT05 |
| *(Desejável)* Job no GitHub Actions que cria um cluster kind, faz o deploy das imagens recém-publicadas e roda um teste de ponta a ponta: cadastro → envio → `CONCLUIDO` → download; vídeo inválido → `ERRO` → e-mail no Mailpit | RT04, RT05 |
| Docker Compose para desenvolvimento, com o `compose.yaml` (nome preferido pela documentação do Docker) na **raiz** do repositório, e Kubernetes local (kind) para demonstração | RT02, stack recomendada |
| O "script de criação de outros recursos" inclui o SQL, o arquivo de definições do RabbitMQ e a criação do bucket no armazenamento de objetos | Entregável (p. 4) |
| API documentada em OpenAPI | RC01, apresentação |
| Imagens Docker com build multi-stage, usuário não root e versões fixas; a versão do ffmpeg que vale é a da imagem, fixada e documentada | RC03 (corrige o projeto base) |

### 8.3 Decisões da etapa 2 e pendentes

Cada decisão foi apresentada com as alternativas e a recomendação. As aprovadas estão detalhadas na seção 8.2.

| ID | Decisão | Alternativas avaliadas | Resultado |
|---|---|---|---|
| DP01 | De onde vem o e-mail da notificação | E-mail em todos os eventos desde o envio; notificação consulta a autenticação por HTTP; notificação mantém cópia dos usuários; **serviço de vídeos pede a notificação ao confirmar o `ERRO`** | Aprovada em 14/12/2026 |
| DP02 | Download autenticado (um link `<a href>` não envia o cabeçalho `Authorization`) | `fetch` com blob (zip inteiro na memória); token em cookie HttpOnly (muda a autenticação de toda a API); URL pré-assinada do armazenamento (expõe o armazenamento; assinatura quebra atrás de proxy); **link temporário servido pelo serviço de vídeos** | Aprovada em 14/12/2026 |
| DP03 | Assinatura do token | HMAC (todo serviço que valida pode emitir); validação só no gateway (inviável com nginx gratuito); sessão no servidor (acoplamento, Redis obrigatório); **Ed25519** | Aprovada em 14/12/2026 |
| DP04 | Atualização da lista de status | **Polling inteligente**; Server-Sent Events (exige distribuir eventos entre réplicas); WebSocket | Aprovada em 14/12/2026 |
| DP05 | Proxy reverso / API Gateway | **nginx**; gateway próprio em Go (quinto serviço para manter); Traefik, Envoy ou Kong (tecnologia nova sem necessidade) | Aprovada em 14/12/2026 |
| DP06 | Migrações do banco | Ferramenta externa; scripts de inicialização do container (só rodam com banco vazio); **SQL puro aplicado pelo serviço, com advisory lock** | Aprovada em 14/12/2026 |
| DP07 | Lint no CI | Só `gofmt` e `go vet`; **golangci-lint com cinco linters**; staticcheck sozinho (não pega erro ignorado) | Aprovada em 14/12/2026 |
| DP08 | Mecanismo de escala automática | KEDA, escalando pelo tamanho da fila (reduz até zero réplicas); HPA nativo, escalando pela CPU (sem componente extra; não reduz até zero por padrão) | **Pendente:** início da etapa do Kubernetes. Recomendação inicial: KEDA |
| DP09 | Como fazer a retenção (RL15) | Regras de ciclo de vida do armazenamento (o banco não fica sabendo); **rotina periódica no serviço de vídeos** | Aprovada em 14/12/2026 |
| DP10 | Armazenamento de objetos, após o MinIO ser descontinuado | **SeaweedFS**; RustFS (mais jovem); Garage (configuração por linha de comando); AIStor Free (licença proprietária) | Aprovada em 14/12/2026 (ADR 0017) |
| DP11 | Cliente do RabbitMQ e novas tentativas | **Cliente AMQP 1.0 oficial e espera embutida das filas quorum**; `amqp091-go` (sem reconexão automática) e filas de nova tentativa com TTL (6 filas e código de republicação) | Aprovada em 14/12/2026 (ADR 0018) |
| DP12 | Identificador do algoritmo no JWT | **`Ed25519`** (RFC 9864); `EdDSA` (obsoleto) | Aprovada em 14/12/2026 (ADR 0019) |

### 8.4 Dependências externas

A regra do projeto é usar a biblioteca padrão e só aceitar dependência externa em último caso, com aprovação.

| Necessidade | Solução | Status |
|---|---|---|
| Hash de senha | `crypto/pbkdf2` (biblioteca padrão) | Aprovado, sem dependência |
| UUID | Pacote `uuid` (biblioteca padrão do Go 1.27), versão 7 | Aprovado, sem dependência |
| JWT | `crypto/ed25519` + `encoding/base64` + `encoding/json/v2` (biblioteca padrão; a documentação do Go recomenda o v2 para código novo, e ele recusa nomes repetidos e UTF-8 inválido), com testes de assinatura, algoritmo e expiração | Aprovado, sem dependência (DP03) |
| Token de download | `crypto/hmac` (biblioteca padrão) | Aprovado, sem dependência (DP02) |
| Migrações | Arquivos SQL e rotina própria em Go, com *advisory lock* | Aprovado, sem dependência (DP06) |
| Redis | Cliente mínimo escrito à mão (o protocolo RESP é texto simples), na camada de infraestrutura | Aprovado, sem dependência (faixa desejável) |
| Métricas Prometheus | Formato de exposição em texto, escrito à mão (contadores, medidores e histogramas simples) | Aprovado, sem dependência (painéis elaborados na faixa desejável) |
| PostgreSQL | `pgx` (MIT, 5 módulos indiretos), usado só como driver da interface `database/sql` da biblioteca padrão: o protocolo é binário e exige autenticação SCRAM. Importado em um único pacote, `compartilhado/bancodedados` | Aprovado em 14/12/2026 |
| RabbitMQ (AMQP 1.0) | `rabbitmq-amqp-go-client`, cliente oficial recomendado pela equipe do RabbitMQ para aplicações novas, com reconexão automática; traz dependências indiretas (cliente AMQP 1.0 da Azure, OpenTelemetry, entre outras) | Aprovado em 14/12/2026 (DP11) |
| Armazenamento S3 | `minio-go` (Apache 2.0, mantido, compatível com qualquer servidor S3; 18 módulos indiretos, isolados na infraestrutura): a assinatura SigV4 e o envio em partes, necessário porque o tamanho do vídeo só é conhecido no fim do upload, são arriscados de fazer à mão | Aprovado em 14/12/2026 |
| Proxy reverso | nginx, imagem oficial com versão fixada: componente de infraestrutura, fora do código | Aprovado (DP05) |
| Lint | golangci-lint v2.16.0: ferramenta de CI, fora do código e do `go.mod` | Aprovado (DP07) |

**Versões fixadas (aprovadas em 14/12/2026):**

- Módulos Go: `pgx` v5.11.0, `rabbitmq-amqp-go-client` v1.6.1 e `minio-go` v7.4.1, importados só em `compartilhado/bancodedados`, `compartilhado/mensageria` e `compartilhado/armazenamento`. O cliente do RabbitMQ é fixado com `@v1.6.1`: o proxy de módulos do Go também lista uma tag `v1.10.1`, criada por engano e apagada do GitHub, sem versão publicada, que o `@latest` escolheria.
- Imagens da infraestrutura: PostgreSQL 18.7 (não a 19.0, ainda fora dos testes do `pgx`), RabbitMQ 4.4.1 com o painel de gestão, SeaweedFS 4.57, Redis 8.6.10, nginx 1.30.9, Mailpit v1.35.1, Prometheus v3.17.0 e Grafana 13.3.3.
- Imagens dos serviços: compilação em `golang:1.27.5-alpine3.25` e execução em `alpine:3.25`, com usuário sem privilégios de uid e gid fixos (10001); o processador usa o ffmpeg 9.1 do Alpine.

---

## 9. Arquitetura proposta

### 9.1 Visão geral

```mermaid
flowchart LR
    usuario(["Usuário no navegador"]) --> proxy["nginx: proxy reverso / API Gateway<br/>serve a página web"]
    proxy --> autenticacao["Serviço de Autenticação"]
    proxy --> videos["Serviço de Vídeos"]
    autenticacao --> postgres[("PostgreSQL")]
    autenticacao -->|"pedido do link de senha nova"| rabbitmq
    videos --> postgres
    videos --> redis[("Redis<br/>cache de status")]
    videos --> armazenamento[("Armazenamento de objetos<br/>SeaweedFS: vídeos e zips")]
    videos -->|"vídeo enviado e pedido de notificação, via outbox"| rabbitmq{{"RabbitMQ<br/>filas quorum"}}
    rabbitmq --> processador["Processador de Vídeos<br/>N réplicas + ffmpeg"]
    processador --> armazenamento
    processador -->|"video.processando, video.processado, video.falhou"| rabbitmq
    rabbitmq -->|"eventos de status"| videos
    rabbitmq -->|"pedido de notificação"| notificacao["Serviço de Notificação"]
    notificacao --> postgres
    notificacao --> email["SMTP<br/>Mailpit na demonstração"]
    escalador["Escala automática<br/>KEDA ou HPA, a decidir"] -.->|"ajusta réplicas"| processador
    prometheus["Prometheus"] -.->|"coleta métricas"| autenticacao
    prometheus -.-> videos
    prometheus -.-> processador
    prometheus -.-> notificacao
    grafana["Grafana"] -.-> prometheus
```

### 9.2 Fluxo de um vídeo (sem perda de pedido)

1. O usuário faz login (nome de usuário e senha) e recebe um token assinado com Ed25519, que cada serviço valida com a chave pública.
2. Ele envia um ou mais vídeos, vendo o progresso de cada envio. Para cada um, o serviço de vídeos valida extensão, tamanho e assinatura, grava o arquivo no armazenamento de objetos em streaming e, **numa única transação**, grava o registro (`RECEBIDO`) e o evento `video.enviado` na tabela de outbox. Responde `202`.
3. Um publicador lê a outbox e envia o evento ao RabbitMQ, marcando como publicado só depois da confirmação do broker.
4. Uma réplica do processador consome a mensagem, publica `video.processando`, confere o vídeo com o `ffprobe` (legível e dentro da duração máxima), roda o ffmpeg (com tempo máximo), gera o zip e grava no armazenamento de objetos. Publica `video.processado` com confirmação do broker e **só então** confirma (*accept*) a mensagem de entrada. Se cair no meio, a mensagem volta para a fila, e o limite de entregas da fila quorum impede um loop infinito: ao passar do limite, a mensagem morta leva o vídeo a `ERRO`, com notificação.
5. Em caso de falha temporária, o processador devolve a mensagem marcando falha, e o RabbitMQ espera antes de reentregá-la (30 s, 60 s, 90 s). Esgotadas as tentativas, a mensagem vai para as mensagens mortas, e o vídeo vai para `ERRO`. Falhas permanentes (vídeo ilegível, formato não permitido ou longo demais) não são repetidas: o processador publica `video.falhou` e confirma a mensagem.
6. O serviço de vídeos consome os eventos de status, aplica só as transições para a frente (eventos atrasados são descartados) e atualiza o banco e o cache. Quando confirma a transição para `CONCLUIDO` ou `ERRO`, grava na outbox, na mesma transação, um pedido de notificação com o e-mail do dono (guardado no envio, a partir do token) e o resultado. O serviço de notificação consome esse pedido, confere na sua tabela se já notificou aquele vídeo e envia o e-mail.
7. A página atualiza a lista por polling enquanto houver vídeo em andamento. Para baixar um zip `CONCLUIDO`, ela pede um link temporário ao serviço de vídeos, que confere o dono e devolve uma URL válida por poucos minutos; o serviço transmite o zip do armazenamento de objetos em streaming. O vídeo original é apagado na conclusão; uma rotina periódica apaga os arquivos vencidos, e o download de um zip expirado responde `410 Gone`.

Os nomes e formatos exatos das rotas, dos eventos e das tabelas estão nos [contratos](contratos/README.md). Os diagramas C4, os diagramas de sequência de cada fluxo e os ADRs estão em [`arquitetura/`](arquitetura/README.md) e [`adr/`](adr/README.md).

### 9.3 Estrutura de pastas (monorepo)

```
fiapx-processador-videos/
├── README.md
├── CONTRIBUTING.md                # Convenções do time
├── compose.yaml                   # Sistema completo para desenvolvimento
├── go.work                        # Workspace Go: o módulo compartilhado e um módulo por serviço
├── .golangci.yml                  # Linters do golangci-lint, para todos os módulos
├── compartilhado/                 # Código usado por mais de um serviço: token de acesso, migrações, HTTP, configuração, conexão com o banco
├── docs/                          # Análise, arquitetura (C4, sequências), ADRs, OpenAPI, roteiro do vídeo
├── web/                           # Página web (HTML, CSS e JS puros)
├── servicos/
│   ├── autenticacao/
│   ├── videos/
│   ├── processador/
│   └── notificacao/
├── infra/
│   ├── banco_de_dados/            # Criação dos schemas e de um usuário de banco por serviço
│   ├── mensageria/                # Arquivo de definições do RabbitMQ: exchanges, filas e mensagens mortas
│   ├── testes/                    # Verificação da infraestrutura local, também rodada no CI
│   ├── criar_arquivo_env.sh       # Cria ou completa o .env com segredos aleatórios e as chaves do token
│   ├── monitoramento/             # Prometheus e painéis do Grafana
│   ├── proxy/                     # Configuração do nginx
│   └── kubernetes/                # Manifestos e configuração da escala automática
└── .github/workflows/             # CI/CD
```

Cada serviço segue Clean Architecture:

```
servicos/videos/
├── go.mod
├── Dockerfile
├── cmd/servidor/main.go           # Só monta as dependências e inicia o serviço
├── migracoes/                     # Arquivos SQL numerados, só para a frente, do schema deste serviço
├── testes/                        # Testes ponta a ponta, com o serviço rodando no compose
└── internal/
    ├── dominio/                   # Go puro: entidades, máquina de estados, regras, erros, interfaces de repositório
    ├── casosdeuso/                # Go puro: EnviarVideo, ListarStatusVideos, BaixarArquivoFrames...
    ├── adaptadores/               # HTTP, repositórios, publicadores e consumidores de mensagens
    └── infraestrutura/            # PostgreSQL, RabbitMQ, Redis, armazenamento S3, configuração
```

---

## 10. Plano de trabalho

### 10.1 Etapas

1. **Ambiente, repositório e convenções:** Go, ffmpeg, Git, GitHub, `CONTRIBUTING.md` com as convenções do time e **CI básico** (`gofmt`, `go vet`, `go test -cover` com o resumo da cobertura), ativado assim que existir o primeiro módulo Go.
2. **Arquitetura e contratos:** decisões DP01 a DP07 e DP09 a DP12 (aprovadas em 14/12/2026), revisão das fontes oficiais de cada componente com testes práticos dos pontos novos, documentação (C4, sequências, ADRs), OpenAPI das rotas, formato dos eventos e modelo de dados. Com os contratos prontos, as frentes trabalham em paralelo.
3. **Infraestrutura local:** `compose.yaml` com PostgreSQL, RabbitMQ 4.4, Redis, SeaweedFS e Mailpit, volumes persistentes, script de criação do banco, topologia do RabbitMQ e criação do bucket.
4. Serviço de autenticação.
5. Serviço de vídeos (upload, outbox, máquina de estados, status, cache, link temporário de download, pedido de notificação, retenção).
6. Processador de vídeos (consumo, ffprobe, ffmpeg, zip, tentativas, desligamento gracioso).
7. Serviço de notificação.
8. nginx e página web (com progresso do envio, polling da lista e download por link temporário).
9. Monitoramento (métricas, Prometheus, painéis do Grafana) e rota `GET /saude` do processador, no mesmo servidor HTTP interno das métricas. A rota de saúde fica mesmo que as métricas encolham, porque o Kubernetes pode usá-la na etapa 11.
10. Entrega contínua: imagens multi-arquitetura publicadas no GHCR (e, se houver tempo, o teste de ponta a ponta no kind dentro do CI). Inclui uma medição única do tempo do ffmpeg no Linux x64, com um vídeo de 10 min em 1080p, para confirmar o limite de 3 min.
11. Kubernetes com kind e escala automática (DP08 no início desta etapa).
12. Teste de carga demonstrando que nenhum pedido se perde em picos.
13. README final, revisão da documentação e roteiro do vídeo.

Cada etapa só termina com os testes passando no CI.

### 10.2 Divisão sugerida (5 pessoas)

| Frente | Responsabilidade |
|---|---|
| 1 | Infraestrutura: Compose, Kubernetes, escala automática, CI/CD |
| 2 | Serviço de autenticação, proxy reverso e página web |
| 3 | Serviço de vídeos: upload, outbox, status, cache, download, retenção |
| 4 | Processador de vídeos: fila, ffprobe, ffmpeg, zip, tentativas, DLQ |
| 5 | Notificação, monitoramento, documentação de arquitetura e roteiro do vídeo |

### 10.3 Cronograma sugerido

| Período | Entrega |
|---|---|
| 14/12 – 20/12 | Repositório, `CONTRIBUTING.md`, CI básico, documentação de arquitetura, contratos, Compose com a infraestrutura |
| 21/12 – 03/01 | Serviços com testes (ritmo reduzido pelas festas) |
| 04/01 – 10/01 | Fluxo completo no Compose, página web, entrega contínua das imagens |
| 11/01 – 17/01 | Kubernetes com escala automática, monitoramento, teste de carga |
| 18/01 – 19/01 | Ajustes finais e **congelamento do código em 19/01** |
| 20/01 – 22/01 | README, revisão da documentação, gravação do vídeo e entrega |

### 10.4 Riscos

| Risco | Mitigação |
|---|---|
| Festas de fim de ano reduzem o ritmo | Contratos prontos até 20/12, para cada frente avançar de forma independente |
| Integração tardia entre os serviços | Fluxo completo no Compose até 10/01, antes do Kubernetes |
| Kubernetes e escala automática levarem mais tempo que o previsto | O Compose já entrega o sistema funcionando; o Kubernetes é a camada de demonstração de escala |
| Convenções aplicadas de forma diferente pelos 5 integrantes | `CONTRIBUTING.md` versionado e conferência das convenções na revisão de cada PR |
| O que é escrito à mão (JWT, cliente do Redis, métricas) consumir mais tempo que o previsto | Linha de corte (seção 10.5): o que é desejável encolhe ou sai sem descumprir o PDF |
| Vídeo passar de 10 minutos | Roteiro escrito com o tempo por bloco (seção 10.6) e cronometrado antes da gravação |
| Componente ou padrão ficar obsoleto durante o projeto (como o MinIO e o `EdDSA`, descobertos na revisão de 14/12/2026) | Conferir nas fontes oficiais a situação de cada componente antes de usá-lo; recursos recentes (espera embutida do RabbitMQ, SeaweedFS) validados por testes práticos, com alternativas já identificadas |

### 10.5 Linha de corte do escopo

Se o prazo apertar, o que é desejável sai ou encolhe sem descumprir o PDF.

| Faixa | Itens |
|---|---|
| **Obrigatório** | RF01 a RF08, RT01 a RT05 e os entregáveis da p. 4; os requisitos levantados RL01 a RL11 e RL13 a RL20; as decisões de confiabilidade do RF05 e os controles de segurança da versão enxuta (seção 8.2) |
| **Desejável** | Cache no Redis (o sistema funciona lendo direto do PostgreSQL); escala pelo tamanho da fila com KEDA (o mínimo é escala automática por CPU); painéis elaborados no Grafana (o mínimo são poucas métricas simples, RL12); OpenAPI completa com exemplos (o mínimo são as rotas e os formatos); teste de ponta a ponta no kind dentro do CI; endurecimento extra de segurança (sistema de arquivos somente leitura nos containers, limite de resolução do vídeo, Actions fixadas por SHA, senha no Redis, `govulncheck` no CI, alertas do Dependabot); login com o Google (detalhado abaixo) |

**Login com o Google (desejável, registrado em 21/12/2026; só depois da linha de corte):** não vem de requisito do PDF, que pede usuário e senha (RF06, p. 3), e o login com senha continua obrigatório. Seria uma opção a mais, com o ganho de o e-mail chegar já verificado pelo Google (RF08, p. 3). Se entrar, vira um requisito levantado (`RLnn`) e precisa destas decisões antes do código:

- Fluxo com código de autorização no servidor, sem biblioteca JavaScript do Google, conferindo `state`, `nonce`, emissor, público e validade do token. Antes de implementar, conferir nas fontes oficiais o suporte a PKCE e se os escopos `openid email profile` dispensam a verificação do app.
- Tabela de identidades externas (usuário, provedor e identificador `sub` do Google) numa migração nova, com a conta podendo existir sem senha.
- Nome de usuário escolhido no primeiro acesso ou gerado automaticamente, porque o Google não fornece um e o login usa um (RL02).
- Nunca ligar automaticamente a uma conta existente com o mesmo e-mail: o cadastro não verifica o e-mail, então a ligação automática deixaria quem cadastrou o Gmail de outra pessoa entrar na conta dela. Recusar ou exigir o login com senha antes de ligar.
- Token entregue à página por um código de uso único, nunca na URL.
- Falso provedor nos testes, porque o CI e o ponta a ponta não entram no Google de verdade.
- Credenciais do app no `.env` de cada integrante; a demonstração passa a depender da internet.

Estimativa: 3 a 4 dias de trabalho, mais a revisão.

### 10.6 Roteiro do vídeo (máximo de 10 minutos, p. 4)

| Tempo | Bloco |
|---|---|
| 0:00 – 1:00 | Contexto e problemas do projeto base, com o "antes e depois" da colisão de timestamp |
| 1:00 – 3:30 | Documentação e arquitetura escolhida |
| 3:30 – 8:30 | Projeto funcionando: cadastro e login, envio de vários vídeos com progresso, status, download, vídeo inválido → `ERRO` → e-mail, pico de envios com escala automática, painéis |
| 8:30 – 9:30 | Qualidade: testes, cobertura e CI/CD |
| 9:30 – 10:00 | Encerramento |

Meta de gravação: 9 minutos e 30 segundos, para ter folga em relação ao limite.
