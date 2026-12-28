#!/usr/bin/env bash
# Verifica a infraestrutura local subida pelo compose.yaml: isolamento do banco por servico
# (ADR 0012), topologia do RabbitMQ igual ao contrato (docs/contratos/eventos.md), bucket e
# autenticacao do armazenamento, senha do Redis, SMTP de teste, coleta das metricas, painel do
# Grafana, rastreamento e persistencia dos dados depois de recriar os containers (RF05). Roda localmente e no CI.
# Atencao: recria os containers da infraestrutura (docker compose down e up, sem apagar volumes).
set -uo pipefail

pasta_raiz=$(cd "$(dirname "$0")/../.." && pwd)
cd "$pasta_raiz" || exit 1
set -a
# shellcheck disable=SC1091
. ./.env
set +a

readonly endereco_s3="http://127.0.0.1:8333"
readonly endereco_gestao_rabbitmq="http://127.0.0.1:15672/api"
readonly endereco_mailpit="http://127.0.0.1:8025/api/v1"
readonly endereco_prometheus="http://127.0.0.1:9090/api/v1"
readonly endereco_grafana="http://127.0.0.1:3000/api"
readonly endereco_jaeger="http://127.0.0.1:16686/api/v3"
readonly nome_bucket="fiapx-arquivos"
readonly chave_objeto_verificacao="verificacao/infraestrutura.txt"
readonly conteudo_verificacao="verificacao da infraestrutura"
readonly fila_verificacao="verificacao.persistencia"
readonly assunto_email_verificacao="verificacao-infraestrutura"
quantidade_falhas=0

registrar_verificacao() {
    local descricao="$1"
    shift
    if "$@" >/dev/null 2>&1; then
        echo "OK      $descricao"
    else
        echo "FALHOU  $descricao"
        quantidade_falhas=$((quantidade_falhas + 1))
    fi
}

negar() {
    ! "$@"
}

# ---------- PostgreSQL ----------

# Conecta pelo nome "postgres", pela rede do Compose, como os servicos: dentro do proprio
# container, 127.0.0.1 e confiavel (trust) na imagem oficial e nao testaria a senha
executar_sql_como() {
    local nome_usuario="$1" senha_usuario="$2" comando_sql="$3"
    docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -tA \
        "postgresql://$nome_usuario:$senha_usuario@postgres:5432/fiapx" -c "$comando_sql"
}

senha_do_servico() {
    local nome_servico="$1"
    case "$nome_servico" in
        autenticacao) echo "$SENHA_BANCO_AUTENTICACAO" ;;
        videos) echo "$SENHA_BANCO_VIDEOS" ;;
        notificacao) echo "$SENHA_BANCO_NOTIFICACAO" ;;
        *) echo "servico sem senha conhecida: $nome_servico" >&2; return 1 ;;
    esac
}

usuario_usa_o_proprio_schema() {
    local nome_servico="$1"
    [[ "$(executar_sql_como "usuario_$nome_servico" "$(senha_do_servico "$nome_servico")" "SHOW search_path")" = "$nome_servico" ]]
}

usuario_cria_tabela_no_proprio_schema() {
    local nome_servico="$1"
    executar_sql_como "usuario_$nome_servico" "$(senha_do_servico "$nome_servico")" \
        "CREATE TABLE verificacao_infraestrutura (id integer); DROP TABLE verificacao_infraestrutura;"
}

usuario_cria_tabela_em_outro_schema() {
    local nome_schema="$1"
    executar_sql_como usuario_videos "$SENHA_BANCO_VIDEOS" "CREATE TABLE $nome_schema.verificacao_infraestrutura (id integer)"
}

usuario_entra_com_senha_errada() {
    executar_sql_como usuario_videos "senha-errada" "SELECT 1"
}

verificar_postgres() {
    local nome_servico
    for nome_servico in autenticacao videos notificacao; do
        registrar_verificacao "PostgreSQL: usuario_$nome_servico usa o schema $nome_servico" usuario_usa_o_proprio_schema "$nome_servico"
        registrar_verificacao "PostgreSQL: usuario_$nome_servico cria tabelas no proprio schema" usuario_cria_tabela_no_proprio_schema "$nome_servico"
    done
    registrar_verificacao "PostgreSQL: usuario_videos nao cria tabela no schema autenticacao" negar usuario_cria_tabela_em_outro_schema autenticacao
    registrar_verificacao "PostgreSQL: usuario_videos nao cria tabela no schema public" negar usuario_cria_tabela_em_outro_schema public
    registrar_verificacao "PostgreSQL: senha errada e recusada" negar usuario_entra_com_senha_errada
}

# ---------- RabbitMQ ----------

topologia_igual_ao_arquivo_de_definicoes() {
    docker compose exec -T rabbitmq rabbitmqctl -q export_definitions - |
        python3 -c '
import json, sys
broker = json.load(sys.stdin)
esperado = json.load(open("infra/mensageria/definicoes.json"))
def normalizar(itens, campos):
    return sorted(json.dumps({campo: item[campo] for campo in campos}, sort_keys=True) for item in itens)
campos_exchange = ["name", "type", "durable", "auto_delete", "arguments"]
campos_fila = ["name", "durable", "auto_delete", "arguments"]
campos_politica = ["name", "pattern", "apply-to", "priority", "definition"]
campos_ligacao = ["source", "destination", "destination_type", "routing_key", "arguments"]
filas_broker = [fila for fila in broker["queues"] if fila["name"] != "verificacao.persistencia"]
iguais = (
    normalizar([e for e in broker["exchanges"] if e["name"].startswith("fiapx.")], campos_exchange) == normalizar(esperado["exchanges"], campos_exchange)
    and normalizar(broker["policies"], campos_politica) == normalizar(esperado["policies"], campos_politica)
    and normalizar(filas_broker, campos_fila) == normalizar(esperado["queues"], campos_fila)
    and normalizar([l for l in broker["bindings"] if l["source"]], campos_ligacao) == normalizar(esperado["bindings"], campos_ligacao)
)
sys.exit(0 if iguais else 1)
'
}

usuario_rabbitmq_autentica() {
    docker compose exec -T rabbitmq rabbitmqctl -q authenticate_user "$USUARIO_RABBITMQ" "$SENHA_RABBITMQ"
}

chamar_api_gestao_rabbitmq() {
    local metodo="$1" caminho="$2" corpo="${3:-}"
    curl -fsS -u "$USUARIO_RABBITMQ:$SENHA_RABBITMQ" -X "$metodo" \
        -H "content-type: application/json" ${corpo:+--data "$corpo"} "$endereco_gestao_rabbitmq$caminho"
}

criar_fila_e_publicar_mensagem_persistente() {
    chamar_api_gestao_rabbitmq PUT "/queues/%2F/$fila_verificacao" \
        '{"durable":true,"arguments":{"x-queue-type":"quorum"}}' &&
        chamar_api_gestao_rabbitmq POST "/exchanges/%2F/amq.default/publish" \
            "{\"properties\":{\"delivery_mode\":2},\"routing_key\":\"$fila_verificacao\",\"payload\":\"$conteudo_verificacao\",\"payload_encoding\":\"string\"}" |
        grep -q '"routed":true'
}

mensagem_persistente_continua_na_fila() {
    docker compose exec -T rabbitmq rabbitmqctl -q list_queues name messages |
        awk -v fila="$fila_verificacao" '$1 == fila && $2 == 1 { encontrada = 1 } END { exit !encontrada }'
}

apagar_fila_de_verificacao() {
    chamar_api_gestao_rabbitmq DELETE "/queues/%2F/$fila_verificacao"
}

verificar_rabbitmq() {
    registrar_verificacao "RabbitMQ: topologia igual a infra/mensageria/definicoes.json" topologia_igual_ao_arquivo_de_definicoes
    registrar_verificacao "RabbitMQ: usuario da aplicacao autentica" usuario_rabbitmq_autentica
}

# ---------- Armazenamento de objetos (SeaweedFS) ----------

requisitar_s3() {
    local credencial="$1" metodo="$2" caminho="$3"
    shift 3
    curl -sS -o /dev/null -w '%{http_code}' -X "$metodo" \
        ${credencial:+--aws-sigv4 "aws:amz:us-east-1:s3" --user "$credencial"} "$@" "$endereco_s3$caminho"
}

s3_responde_com_codigo() {
    local codigo_esperado="$1"
    shift
    [[ "$(requisitar_s3 "$@")" = "$codigo_esperado" ]]
}

credencial_aplicacao() {
    echo "$CHAVE_ACESSO_ARMAZENAMENTO:$CHAVE_SECRETA_ARMAZENAMENTO"
}

gravar_objeto_de_verificacao() {
    s3_responde_com_codigo 200 "$(credencial_aplicacao)" PUT "/$nome_bucket/$chave_objeto_verificacao" --data-binary "$conteudo_verificacao"
}

objeto_de_verificacao_continua_gravado() {
    [[ "$(curl -fsS --aws-sigv4 "aws:amz:us-east-1:s3" --user "$(credencial_aplicacao)" \
        "$endereco_s3/$nome_bucket/$chave_objeto_verificacao")" = "$conteudo_verificacao" ]]
}

apagar_objeto_de_verificacao() {
    s3_responde_com_codigo 204 "$(credencial_aplicacao)" DELETE "/$nome_bucket/$chave_objeto_verificacao"
}

verificar_armazenamento() {
    registrar_verificacao "Armazenamento: bucket $nome_bucket existe e a credencial lista" \
        s3_responde_com_codigo 200 "$(credencial_aplicacao)" GET "/$nome_bucket?list-type=2"
    registrar_verificacao "Armazenamento: acesso anonimo e recusado" \
        s3_responde_com_codigo 403 "" GET "/$nome_bucket?list-type=2"
    registrar_verificacao "Armazenamento: credencial errada e recusada" \
        s3_responde_com_codigo 403 "$CHAVE_ACESSO_ARMAZENAMENTO:segredo-errado" GET "/$nome_bucket?list-type=2"
}

# ---------- Redis ----------

redis_responde_com_senha() {
    [[ "$(docker compose exec -T redis redis-cli ping)" = "PONG" ]]
}

redis_responde_sem_senha() {
    docker compose exec -T redis sh -c 'env -u REDISCLI_AUTH redis-cli ping' | grep -qx PONG
}

verificar_redis() {
    registrar_verificacao "Redis: responde com a senha" redis_responde_com_senha
    registrar_verificacao "Redis: recusa comandos sem a senha" negar redis_responde_sem_senha
}

# ---------- Mailpit ----------

enviar_email_de_verificacao() {
    printf 'Subject: %s\r\n\r\nverificacao\r\n' "$assunto_email_verificacao" |
        curl -fsS smtp://127.0.0.1:1025 --mail-from verificacao@fiapx.local \
            --mail-rcpt usuario@fiapx.local --upload-file -
}

email_de_verificacao_chegou() {
    curl -fsS "$endereco_mailpit/search?query=subject:$assunto_email_verificacao" | grep -q '"messages_count":1'
}

apagar_email_de_verificacao() {
    curl -fsS -X DELETE "$endereco_mailpit/search?query=subject:$assunto_email_verificacao"
}

verificar_mailpit() {
    registrar_verificacao "Mailpit: recebe e-mail pelo SMTP" enviar_email_de_verificacao
    registrar_verificacao "Mailpit: e-mail aparece na caixa de entrada" email_de_verificacao_chegou
    registrar_verificacao "Mailpit: limpeza do e-mail de verificacao" apagar_email_de_verificacao
}

# ---------- nginx ----------

responde_com_status() {
    local caminho="$1" codigo_esperado="$2"
    [[ "$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:8080$caminho")" = "$codigo_esperado" ]]
}

pagina_tem_politica_de_seguranca() {
    curl -sf -D - -o /dev/null http://127.0.0.1:8080/ | grep -qi "^content-security-policy: default-src 'none'"
}

# O codigo do erro prova que quem respondeu foi o servico, e nao o proprio nginx
servico_de_autenticacao_responde() {
    curl -s http://127.0.0.1:8080/api/autenticacao/rota-inexistente | grep -q NAO_ENCONTRADO
}

verificar_nginx() {
    registrar_verificacao "nginx: entrega a pagina com a politica de seguranca" pagina_tem_politica_de_seguranca
    registrar_verificacao "nginx: encaminha a API de videos, que exige token" responde_com_status /api/videos 401
    registrar_verificacao "nginx: encaminha a API de autenticacao" servico_de_autenticacao_responde
    registrar_verificacao "nginx: nao expoe a saude dos servicos" responde_com_status /saude 404
    registrar_verificacao "nginx: nao expoe as metricas dos servicos" responde_com_status /metricas 404
}

# ---------- Monitoramento (Prometheus e Grafana) ----------

consulta_prometheus_devolve() {
    local consulta="$1" valor_esperado="$2"
    curl -fsS --get "$endereco_prometheus/query" --data-urlencode "query=$consulta" |
        python3 -c '
import json, sys
resultado = json.load(sys.stdin)["data"]["result"]
sys.exit(0 if resultado and resultado[0]["value"][1] == sys.argv[1] else 1)
' "$valor_esperado"
}

# Logo depois de subir, o Prometheus ainda nao fez a primeira coleta
prometheus_coleta_o_alvo() {
    local nome_alvo="$1"
    for _ in {1..30}; do
        consulta_prometheus_devolve "min(up{job=\"$nome_alvo\"})" 1 && return 0
        sleep 2
    done
    return 1
}

grafana_responde_com_codigo() {
    local codigo_esperado="$1" senha="$2" caminho="$3"
    [[ "$(curl -s -o /dev/null -w '%{http_code}' -u "admin:$senha" "$endereco_grafana$caminho")" = "$codigo_esperado" ]]
}

grafana_consulta_o_prometheus() {
    curl -fsS -u "admin:$SENHA_GRAFANA" "$endereco_grafana/datasources/uid/prometheus/health" | grep -q '"status":"OK"'
}

verificar_monitoramento() {
    local nome_alvo
    for nome_alvo in autenticacao videos processador notificacao rabbitmq; do
        registrar_verificacao "Prometheus: coleta as metricas de $nome_alvo" prometheus_coleta_o_alvo "$nome_alvo"
    done
    registrar_verificacao "Prometheus: separa as metricas por fila" \
        consulta_prometheus_devolve 'count(rabbitmq_detailed_queue_messages{queue="processador.videos-enviados"})' 1
    registrar_verificacao "Grafana: painel do repositorio carregado" \
        grafana_responde_com_codigo 200 "$SENHA_GRAFANA" /dashboards/uid/fiapx-visao-geral
    registrar_verificacao "Grafana: consulta o Prometheus" grafana_consulta_o_prometheus
    registrar_verificacao "Grafana: senha errada e recusada" grafana_responde_com_codigo 401 "senha-errada" /dashboards/uid/fiapx-visao-geral
}

# ---------- Rastreamento (Jaeger) ----------

# Uma rota inexistente basta: todo POST abre um rastro. Os servicos enviam os trechos a cada 5 s
servico_envia_rastros() {
    local nome_servico="$1" caminho="$2"
    curl -s -o /dev/null -X POST "http://127.0.0.1:8080$caminho"
    for _ in {1..15}; do
        curl -fsS "$endereco_jaeger/services" | grep -q "\"$nome_servico\"" && return 0
        sleep 2
    done
    return 1
}

verificar_rastreamento() {
    registrar_verificacao "Jaeger: recebe os rastros da autenticacao" servico_envia_rastros autenticacao /api/autenticacao/rota-inexistente
    registrar_verificacao "Jaeger: recebe os rastros do servico de videos" servico_envia_rastros videos /api/videos/rota-inexistente
}

# ---------- Persistencia (RF05) ----------

criar_tabela_de_persistencia() {
    executar_sql_como usuario_videos "$SENHA_BANCO_VIDEOS" \
        "CREATE TABLE verificacao_persistencia (conteudo text); INSERT INTO verificacao_persistencia VALUES ('$conteudo_verificacao');"
}

linha_continua_no_banco() {
    [[ "$(executar_sql_como usuario_videos "$SENHA_BANCO_VIDEOS" "SELECT conteudo FROM verificacao_persistencia")" = "$conteudo_verificacao" ]]
}

apagar_tabela_de_persistencia() {
    executar_sql_como usuario_videos "$SENHA_BANCO_VIDEOS" "DROP TABLE verificacao_persistencia"
}

recriar_containers() {
    docker compose down && docker compose up -d --wait
}

verificar_persistencia() {
    registrar_verificacao "Persistencia: grava linha no banco" criar_tabela_de_persistencia
    registrar_verificacao "Persistencia: publica mensagem persistente numa fila quorum" criar_fila_e_publicar_mensagem_persistente
    registrar_verificacao "Persistencia: grava objeto no armazenamento" gravar_objeto_de_verificacao
    echo "...     recriando os containers (docker compose down e up, mantendo os volumes)"
    registrar_verificacao "Persistencia: containers recriados e saudaveis" recriar_containers
    registrar_verificacao "Persistencia: linha continua no banco" linha_continua_no_banco
    registrar_verificacao "Persistencia: mensagem continua na fila" mensagem_persistente_continua_na_fila
    registrar_verificacao "Persistencia: objeto continua no armazenamento" objeto_de_verificacao_continua_gravado
    registrar_verificacao "Persistencia: topologia continua igual ao contrato" topologia_igual_ao_arquivo_de_definicoes
    registrar_verificacao "Persistencia: limpeza da tabela de verificacao" apagar_tabela_de_persistencia
    registrar_verificacao "Persistencia: limpeza da fila de verificacao" apagar_fila_de_verificacao
    registrar_verificacao "Persistencia: limpeza do objeto de verificacao" apagar_objeto_de_verificacao
}

verificar_postgres
verificar_rabbitmq
verificar_armazenamento
verificar_redis
verificar_mailpit
verificar_nginx
verificar_monitoramento
verificar_persistencia
# Depois da recriacao dos containers: com o Jaeger vazio, um rastro antigo nao engana a verificacao
verificar_rastreamento

if [[ "$quantidade_falhas" -gt 0 ]]; then
    echo "$quantidade_falhas verificacao(oes) falharam."
    exit 1
fi
echo "Todas as verificacoes passaram."
