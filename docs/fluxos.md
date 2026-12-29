<kbd>[⬅ Voltar ao README](../README.md)</kbd>

[Requisitos](requisitos.md) · [Arquitetura](arquitetura.md) · **Fluxos** · [API](api.md) · [Eventos](eventos.md) · [Banco de dados](banco-de-dados.md) · [Decisões](adr/README.md)

# Fluxos

O que acontece, passo a passo, em cada situação, do cadastro ao download. O foco é a ordem dos passos e o que garante que nenhum pedido se perde (RF05). As rotas estão em [API](api.md), e as mensagens, em [Eventos](eventos.md).

1. [Cadastro e login](#1-cadastro-e-login)
2. [Envio de vídeo](#2-envio-de-vídeo)
3. [Processamento com sucesso](#3-processamento-com-sucesso)
4. [Falhas e notificação de erro](#4-falhas-e-notificação-de-erro)
5. [Acompanhamento e download](#5-acompanhamento-e-download)
6. [Limpeza periódica](#6-limpeza-periódica)

## 1. Cadastro e login

Atende RF06, RL01, RL02, RL18 e RL20.

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuário
    participant P as Página web
    participant N as nginx
    participant A as Serviço de Autenticação
    participant B as PostgreSQL

    U->>P: preenche nome de usuário, e-mail e senha
    P->>N: pede o cadastro
    N->>A: repassa
    A->>A: valida os campos e gera o hash PBKDF2 com salt aleatório
    A->>B: grava o usuário
    alt nome de usuário ou e-mail já cadastrado
        A-->>P: erro com mensagem clara
    else cadastrado
        A-->>P: usuário criado e token, como no login
    end

    U->>P: informa nome de usuário e senha
    P->>N: pede o login
    N->>N: limita as tentativas por IP
    N->>A: repassa
    A->>B: busca o usuário pelo nome de usuário
    A->>A: recalcula o hash e compara em tempo constante
    alt credenciais corretas
        A-->>P: token assinado com Ed25519, válido por 60 minutos
    else credenciais incorretas
        A-->>P: erro com mensagem genérica
    end
```

O token leva o identificador do usuário, o nome de usuário e o e-mail. Os outros serviços o validam com a chave pública, sem consultar a autenticação.

### Senha nova por e-mail

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuário
    participant P as Página web
    participant A as Serviço de Autenticação
    participant B as PostgreSQL
    participant Q as RabbitMQ
    participant T as Serviço de Notificação

    U->>P: informa o e-mail em "Esqueci minha senha"
    P->>A: pede o link (pelo nginx)
    A->>B: busca o usuário pelo e-mail
    alt existe conta
        A->>B: grava o hash do código, no lugar do pedido anterior
        A->>Q: publica senha-nova.solicitada e espera a confirmação
        Q->>T: entrega o pedido
        T->>U: e-mail com o link, válido por 30 minutos
    end
    A-->>P: 202, igual com ou sem conta
    U->>P: abre o link e digita a senha nova
    P->>A: envia o código e a senha (pelo nginx)
    A->>B: apaga o pedido e troca a senha, num comando só
    A-->>P: senha trocada, ou link inválido
```

Se o RabbitMQ estiver fora do ar, só o pedido do link falha, com `503`; cadastro e login continuam funcionando ([ADR 0020](adr/0020-recuperacao-de-senha-por-link.md)).

## 2. Envio de vídeo

Atende RF01, RF04, RF05, RL04, RL05, RL08 e RL17.

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuário
    participant P as Página web
    participant N as nginx
    participant V as Serviço de Vídeos
    participant S as Armazenamento S3
    participant B as PostgreSQL
    participant R as RabbitMQ

    U->>P: seleciona um ou mais vídeos
    loop para cada vídeo, mostrando o progresso do envio
        P->>N: envia o vídeo com o token e o código do envio
        N->>V: repassa em streaming, sem gravar em disco
        V->>V: valida o token, a extensão, o tamanho e a assinatura do arquivo
        alt token inválido ou expirado
            V-->>P: erro de autenticação
        else arquivo recusado
            V-->>P: erro com a mensagem na tela
        else serviço saturado
            V-->>P: 503 com Retry-After
            Note over P: a página reenvia depois do tempo indicado
        else aceito
            V->>S: grava o vídeo em streaming
            V->>B: numa transação, grava o vídeo em RECEBIDO e o evento video.enviado na outbox
            V-->>P: 202 Accepted com o identificador do vídeo
        end
    end

    loop publicador da outbox, em segundo plano
        V->>B: busca eventos pendentes, sem disputa entre réplicas
        V->>R: publica video.enviado como mensagem persistente
        R-->>V: confirmação de publicação
        V->>B: marca o evento como publicado
    end
```

- O vídeo só é aceito (`202`) depois de gravado no armazenamento e registrado no banco. A partir daí, o pedido sobrevive à queda de qualquer serviço.
- Se a conexão cair, a página repete o envio com o mesmo código. Se o vídeo já tinha chegado, o serviço devolve o que existe, sem criar outro ([ADR 0003](adr/0003-mensageria-sem-perda-de-pedidos.md)).
- Se o serviço cair entre gravar no banco e publicar, o evento continua pendente na outbox e é publicado quando o serviço voltar.
- Se o armazenamento gravar e a transação falhar, sobra um objeto órfão, apagado pela limpeza periódica (fluxo 6).
- O nginx recusa sozinho arquivos acima do limite de tamanho, antes de chegar ao serviço.

## 3. Processamento com sucesso

Atende RF02, RF04, RF05, RF07, RL06, RL07, RL14, RL15 e RL19.

```mermaid
sequenceDiagram
    autonumber
    participant R as RabbitMQ
    participant PR as Processador
    participant S as Armazenamento S3
    participant V as Serviço de Vídeos
    participant B as PostgreSQL
    participant C as Redis

    R->>PR: entrega video.enviado
    PR->>R: publica video.processando com o número da tentativa
    R->>V: entrega video.processando
    V->>B: RECEBIDO para PROCESSANDO
    V->>C: invalida a listagem do usuário
    V->>R: confirma a mensagem (accept)

    PR->>S: baixa o vídeo para uma pasta temporária
    PR->>PR: ffprobe confere se é legível e está dentro da duração máxima
    PR->>PR: ffmpeg extrai 1 frame por segundo em PNG
    PR->>PR: gera o zip sem recompressão
    PR->>S: grava o zip
    PR->>R: publica video.processado
    R-->>PR: confirmação de publicação
    PR->>R: confirma a mensagem de entrada (accept)
    PR->>PR: apaga a pasta temporária

    R->>V: entrega video.processado
    V->>B: numa transação, muda para CONCLUIDO e grava o pedido de notificação na outbox
    V->>S: apaga o vídeo original
    V->>C: invalida a listagem do usuário
    V->>R: confirma a mensagem (accept)
```

- O processador só confirma (*accept*) a mensagem de entrada depois que o broker aceitou o `video.processado`. Se ele cair antes, a mensagem é entregue a outra réplica.
- Se a mensagem chegar de novo e o zip já existir no armazenamento, o processador só republica o `video.processado` (idempotência).
- A máquina de estados só anda para a frente: um evento repetido ou atrasado é descartado. Ela aceita pular o `PROCESSANDO` (por exemplo, `RECEBIDO` direto para `CONCLUIDO`) quando esse evento chega depois do resultado, para o vídeo nunca ficar preso.
- O pedido de notificação avisa o dono, por e-mail, de que o zip está pronto. O envio segue os mesmos passos do e-mail de erro ([fluxo 4](#4-falhas-e-notificação-de-erro)).
- Se apagar o vídeo original falhar, a limpeza periódica tenta de novo (fluxo 6).

## 4. Falhas e notificação de erro

Atende RF05, RF08, RL09, RL10 e RL16.

```mermaid
sequenceDiagram
    autonumber
    participant R as RabbitMQ
    participant PR as Processador
    participant V as Serviço de Vídeos
    participant B as PostgreSQL
    participant NT as Serviço de Notificação
    participant M as Servidor SMTP
    actor U as Usuário

    alt falha permanente
        PR->>R: publica video.falhou com o código do motivo
        PR->>R: confirma a mensagem (accept), porque o motivo já está na fila
        R->>V: entrega video.falhou
    else falha temporária ou queda do processador
        PR->>R: devolve a mensagem marcando falha, ou cai sem confirmar
        Note over R: a falha conta para o limite e a reentrega espera 30 s, 60 s e 90 s
        Note over R: passado o limite de entregas, a mensagem vai para as mensagens mortas
        R->>V: entrega a mensagem morta
    end

    V->>B: numa transação, muda para ERRO e grava o pedido de notificação na outbox
    V->>R: publicador da outbox envia o pedido, com confirmação
    R->>NT: entrega o pedido de notificação
    NT->>B: abre a transação e registra o vídeo como notificado
    alt o vídeo ainda não estava registrado
        NT->>M: envia o e-mail com a mensagem amigável
        NT->>B: confirma a transação
    end
    NT->>R: confirma a mensagem (accept)
    M-->>U: e-mail de erro
```

- **Falha permanente** (vídeo ilegível, formato não permitido ou longo demais): vai direto para `ERRO`, sem repetir.
- **Falha temporária** (por exemplo, armazenamento indisponível ou ffmpeg acima do tempo máximo) e **queda do processador** seguem o mesmo caminho: a espera embutida das filas quorum reentrega com espera crescente e, esgotadas as tentativas, a mensagem morta leva o vídeo a `ERRO` ([ADR 0018](adr/0018-amqp-1-0-e-espera-embutida-nas-novas-tentativas.md)).
- O processador nunca devolve a mensagem sem marcar a falha: essa devolução não conta para o limite e poderia repetir para sempre.
- **Mensagens mortas:** o exchange de mensagens mortas entrega uma cópia ao serviço de vídeos, que marca o vídeo como `ERRO`, e guarda outra numa fila para inspeção. Assim, nem um vídeo que derruba o processador fica preso em `PROCESSANDO`.
- O serviço de vídeos pede a notificação **só quando confirma** a transição para o status final, que neste fluxo é `ERRO`. Como ele é final, eventos repetidos não geram um segundo pedido.
- O aviso de vídeo pronto (RL19) segue o mesmo caminho, a partir da transição para `CONCLUIDO` ([fluxo 3](#3-processamento-com-sucesso)).
- O e-mail traz uma mensagem do sistema, nunca a saída do ffmpeg. O e-mail do dono foi gravado com o vídeo no envio, a partir do token.
- Se o SMTP falhar, o pedido volta para nova tentativa pelo mesmo mecanismo de espera embutida. O registro só é confirmado depois do envio, então uma falha no SMTP o desfaz; enquanto ele está aberto, outra réplica com o mesmo vídeo espera. Se o serviço de notificação cair entre enviar o e-mail e confirmar o registro, o e-mail pode sair duas vezes: o sistema garante "pelo menos uma vez", que é o aceitável para uma notificação.

## 5. Acompanhamento e download

Atende RF03, RF07, RL03, RL06 e RL15.

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuário
    participant P as Página web
    participant N as nginx
    participant V as Serviço de Vídeos
    participant C as Redis
    participant B as PostgreSQL
    participant S as Armazenamento S3

    loop a cada 5 s, com vídeo em andamento e a aba visível, ou com um envio pendente
        P->>N: pede a lista de vídeos com o token
        N->>V: repassa
        V->>C: busca a listagem do usuário
        alt não está no cache
            V->>B: consulta os vídeos do usuário
            V->>C: guarda a listagem
        end
        V-->>P: lista com o status de cada vídeo
    end

    U->>P: clica em baixar um vídeo CONCLUIDO
    P->>N: pede o link de download com o token
    N->>V: repassa
    V->>B: o vídeo é do usuário, está CONCLUIDO e o zip não expirou?
    alt sim
        V-->>P: URL com token de download, válida por poucos minutos e só para este vídeo
        P->>N: o navegador abre a URL
        N->>V: repassa
        V->>V: valida o token de download
        V->>S: lê o zip
        V-->>P: transmite o zip em streaming
    else zip expirado
        V-->>P: 410 Gone com mensagem clara
    else vídeo de outro usuário ou inexistente
        V-->>P: não encontrado, sem revelar se o vídeo existe
    end
```

- O token de download é assinado com HMAC pelo próprio serviço de vídeos e não serve para nenhuma outra rota. O armazenamento nunca fica exposto ao navegador.
- Se o Redis estiver fora do ar, o serviço consulta direto o PostgreSQL: o cache acelera, mas não é obrigatório para funcionar.

## 6. Limpeza periódica

Atende RL15 e RF05.

```mermaid
sequenceDiagram
    autonumber
    participant V as Serviço de Vídeos
    participant B as PostgreSQL
    participant S as Armazenamento S3

    loop a cada intervalo configurado, em todas as réplicas
        V->>B: tenta obter o advisory lock da limpeza
        alt obteve o lock
            V->>B: busca zips e vídeos com ERRO fora do prazo de retenção
            V->>S: apaga os arquivos vencidos
            V->>B: registra a expiração, sem mudar o status
            V->>S: apaga os objetos órfãos e os vídeos originais que ficaram para trás
            V->>B: libera o lock
        else outra réplica está limpando
            Note over V: não faz nada neste ciclo
        end
    end
```

- Só uma réplica limpa por vez, graças ao *advisory lock* do PostgreSQL.
- Objetos órfãos só são apagados depois de uma margem de segurança, para não apagar um vídeo cujo envio ainda está em andamento.

---

<kbd>[⬅ Voltar ao README](../README.md)</kbd>
