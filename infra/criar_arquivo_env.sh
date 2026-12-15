#!/bin/sh
# Cria o .env a partir do .env.example, preenchendo cada variavel sem valor com um segredo
# aleatorio. Nunca sobrescreve um .env existente. Usado pelo time e pelo CI.
set -eu

pasta_raiz=$(cd "$(dirname "$0")/.." && pwd)
arquivo_exemplo="$pasta_raiz/.env.example"
arquivo_env="$pasta_raiz/.env"

if [ -e "$arquivo_env" ]; then
    echo "O .env ja existe; nada foi alterado."
    exit 0
fi

gerar_segredo_aleatorio() {
    openssl rand -hex 16
}

umask 077
while IFS= read -r linha; do
    case "$linha" in
        \#* | "") printf '%s\n' "$linha" ;;
        *=) printf '%s%s\n' "$linha" "$(gerar_segredo_aleatorio)" ;;
        *) printf '%s\n' "$linha" ;;
    esac
done <"$arquivo_exemplo" >"$arquivo_env"

echo "O .env foi criado com segredos aleatorios."
