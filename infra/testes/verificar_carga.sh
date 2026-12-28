#!/usr/bin/env bash
# Teste de carga (RF05): envia um pico de 200 videos, 50 ao mesmo tempo, e confere que nenhum se perde. Na
# segunda rodada, derruba o servico de videos, o RabbitMQ e o processador no meio do pico. Precisa do ambiente
# do compose no ar e leva uns 5 minutos. Nao rode junto com outros testes: as quedas os fariam falhar.
set -euo pipefail

cd "$(dirname "$0")/../../backend/servicos/videos"

if [[ -z "$(docker compose ps --status running --quiet nginx)" ]]; then
    echo "Suba o ambiente antes: docker compose up --detach --wait" >&2
    exit 1
fi

# Se o teste parar no meio de uma queda, ate com Ctrl+C, nenhum servico fica fora do ar
trap 'docker compose --progress quiet start videos rabbitmq processador' EXIT

URL_SERVICO_AUTENTICACAO=http://127.0.0.1:8080 \
    URL_SERVICO_VIDEOS=http://127.0.0.1:8080 \
    URL_MAILPIT_TESTES=http://127.0.0.1:8025 \
    go test -tags carga -count=1 -v -timeout 40m -run '^TestCarga$' ./testes/pontaaponta
