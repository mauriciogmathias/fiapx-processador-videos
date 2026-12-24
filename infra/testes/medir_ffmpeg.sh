#!/usr/bin/env bash
# Mede quanto o ffmpeg do processador leva num video pesado de 10 min em 1080p, perto dos 500 MB, com
# 1 CPU, e falha se passar do tempo maximo de 5 min (ADR 0018). Usa o codigo do proprio processador e as
# versoes do Dockerfile dele. Precisa de cerca de 4 GB livres no disco do Docker.
set -euo pipefail

raiz_repositorio=$(cd "$(dirname "$0")/../.." && pwd)
readonly raiz_repositorio
readonly dockerfile_processador="$raiz_repositorio/backend/servicos/processador/Dockerfile"
readonly imagem_medicao=fiapx/medicao-ffmpeg:local
readonly volume_medicao=fiapx-medicao-ffmpeg

# Lidas do Dockerfile: escritas aqui, a medicao seguiria verde com a versao antiga
imagem_go=$(grep -o 'golang:[^ ]*' "$dockerfile_processador")
pacote_ffmpeg=$(grep -o 'ffmpeg~[0-9.]*' "$dockerfile_processador")
imagem_alpine=$(grep -o '^FROM alpine:[^ ]*' "$dockerfile_processador" | cut -d ' ' -f 2)
readonly imagem_go pacote_ffmpeg imagem_alpine

if [[ "$imagem_go" != *"${imagem_alpine/:/}" ]]; then
    echo "O Go ($imagem_go) e a imagem final ($imagem_alpine) usam versoes diferentes do Alpine: a medicao usaria outro ffmpeg." >&2
    exit 1
fi

apagar_volume() {
    docker volume rm --force "$volume_medicao" >/dev/null
}
trap apagar_volume EXIT

echo "Preparando $imagem_go com $pacote_ffmpeg..."
docker build --quiet --tag "$imagem_medicao" - >/dev/null <<DOCKERFILE
FROM $imagem_go
RUN apk add --no-cache "$pacote_ffmpeg"
DOCKERFILE

# Codifica 1 min, com ruido para se parecer com uma filmagem, e o repete 10 vezes: o ffmpeg le o arquivo
# inteiro do mesmo jeito, e gerar fica 10 vezes mais rapido.
echo "Gerando o video de 10 min em 1080p..."
docker run --rm --volume "$volume_medicao:/medicao" "$imagem_medicao" sh -euc '
    ffmpeg -nostdin -v error -f lavfi -i "testsrc2=duration=60:size=1920x1080:rate=30" -vf "noise=alls=12:allf=t" \
        -c:v libx264 -preset veryfast -b:v 6M -maxrate 6M -bufsize 12M -pix_fmt yuv420p /medicao/um_minuto.mp4
    ffmpeg -nostdin -v error -stream_loop 9 -i /medicao/um_minuto.mp4 -c copy /medicao/video.mp4
    rm /medicao/um_minuto.mp4
    ls -lh /medicao/video.mp4
'

echo "Medindo com 1 CPU..."
docker run --rm --volume "$volume_medicao:/medicao" --volume "$raiz_repositorio/backend:/backend:ro" \
    --workdir /backend/servicos/processador --env GOWORK=off --env VIDEO_LONGO_TESTES=/medicao/video.mp4 --env TMPDIR=/medicao \
    --cpus 1 "$imagem_medicao" \
    go test -run '^$' -bench '^BenchmarkExtrairFramesVideoLongo$' -benchtime 1x -timeout 10m ./internal/adaptadores/ferramentasvideo
