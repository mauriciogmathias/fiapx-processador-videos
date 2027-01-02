#!/bin/sh
# Cria o .env a partir do .env.example, preenchendo cada variavel sem valor com um segredo
# aleatorio, e as chaves do token com um par Ed25519 novo. Se o .env ja existe, so acrescenta
# as variaveis que faltam, sem alterar as que ja estao la. Usado pelo time e pelo CI.
set -eu

pasta_raiz=$(cd "$(dirname "$0")/.." && pwd)
arquivo_exemplo="$pasta_raiz/.env.example"
arquivo_env="$pasta_raiz/.env"

variavel_existe_no_env() {
    variavel_procurada=$1
    [ -e "$arquivo_env" ] && grep -q "^$variavel_procurada=" "$arquivo_env"
}

# Conferido antes de escrever: uma falha no meio deixaria o .env com segredos vazios.
exigir_openssl() {
    if ! command -v openssl >/dev/null 2>&1; then
        echo "Instale o openssl para gerar os segredos do .env." >&2
        exit 1
    fi
}

# O LibreSSL do macOS nao gera chaves Ed25519; por isso o par vem de um programa em Go.
gerar_par_chaves_token() {
    if ! command -v go >/dev/null 2>&1; then
        echo "Instale o Go (go.dev/dl) para gerar as chaves do token." >&2
        exit 1
    fi
    par_chaves=$(cd "$pasta_raiz/backend" && go run ./compartilhado/cmd/gerarchavestoken)
    chave_privada_token=$(printf '%s\n' "$par_chaves" | sed -n 's/^CHAVE_PRIVADA_TOKEN=//p')
    chave_publica_token=$(printf '%s\n' "$par_chaves" | sed -n 's/^CHAVE_PUBLICA_TOKEN=//p')
}

# Um .env copiado a mao do .env.example tem linhas com o valor vazio. O script nao as preenche,
# para nao duplicar linhas, e sem este aviso o compose so falharia depois.
recusar_variaveis_vazias() {
    [ -e "$arquivo_env" ] || return 0
    variaveis_vazias=$(sed -n 's/^\([A-Za-z_][A-Za-z0-9_]*\)=$/\1/p' "$arquivo_env" | tr '\n' ' ')
    if [ -n "$variaveis_vazias" ]; then
        echo "O .env tem variaveis vazias: ${variaveis_vazias}preencha ou apague essas linhas e rode de novo." >&2
        exit 1
    fi
}

# As duas chaves so servem juntas: gerar so uma quebraria a validacao dos tokens.
preparar_chaves_token() {
    chave_privada_token=""
    chave_publica_token=""
    if variavel_existe_no_env CHAVE_PRIVADA_TOKEN && variavel_existe_no_env CHAVE_PUBLICA_TOKEN; then
        return
    fi
    if variavel_existe_no_env CHAVE_PRIVADA_TOKEN || variavel_existe_no_env CHAVE_PUBLICA_TOKEN; then
        echo "O .env tem so uma das chaves do token; apague as duas linhas e rode de novo." >&2
        exit 1
    fi
    gerar_par_chaves_token
}

valor_da_variavel() {
    nome_variavel=$1
    valor_exemplo=$2
    case "$nome_variavel" in
        CHAVE_PRIVADA_TOKEN) printf '%s' "$chave_privada_token" ;;
        CHAVE_PUBLICA_TOKEN) printf '%s' "$chave_publica_token" ;;
        *)
            if [ -n "$valor_exemplo" ]; then
                printf '%s' "$valor_exemplo"
            else
                openssl rand -hex 16
            fi
            ;;
    esac
}

criar_env_completo() {
    while IFS= read -r linha; do
        case "$linha" in
            \#* | "") printf '%s\n' "$linha" ;;
            *=*) printf '%s=%s\n' "${linha%%=*}" "$(valor_da_variavel "${linha%%=*}" "${linha#*=}")" ;;
            *) printf '%s\n' "$linha" ;;
        esac
    done <"$arquivo_exemplo" >"$arquivo_env"
    echo "O .env foi criado com segredos aleatorios."
}

# Um .env editado a mao pode terminar sem quebra de linha; sem ela, a variavel nova grudaria
# na ultima linha.
garantir_quebra_de_linha_no_fim() {
    if [ -s "$arquivo_env" ] && [ -n "$(tail -c 1 "$arquivo_env")" ]; then
        printf '\n' >>"$arquivo_env"
    fi
}

acrescentar_variaveis_ausentes() {
    garantir_quebra_de_linha_no_fim
    variaveis_acrescentadas=""
    while IFS= read -r linha; do
        case "$linha" in
            \#* | "") ;;
            *=*)
                nome_variavel=${linha%%=*}
                if ! variavel_existe_no_env "$nome_variavel"; then
                    printf '%s=%s\n' "$nome_variavel" "$(valor_da_variavel "$nome_variavel" "${linha#*=}")" >>"$arquivo_env"
                    variaveis_acrescentadas="$variaveis_acrescentadas $nome_variavel"
                fi
                ;;
        esac
    done <"$arquivo_exemplo"
    if [ -n "$variaveis_acrescentadas" ]; then
        echo "Variaveis acrescentadas ao .env:$variaveis_acrescentadas"
    else
        echo "O .env ja tem todas as variaveis; nada foi alterado."
    fi
}

umask 077
exigir_openssl
recusar_variaveis_vazias
preparar_chaves_token
if [ -e "$arquivo_env" ]; then
    acrescentar_variaveis_ausentes
else
    criar_env_completo
fi
