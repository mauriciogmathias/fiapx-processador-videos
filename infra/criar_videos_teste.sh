#!/bin/sh
# Cria, em ~/videos-fiapx, os arquivos usados no roteiro de teste do README: um video de 1
# minuto, um estragado, dois longos e um que nao e video. Precisa do ambiente do compose no ar,
# porque os longos sao gerados com o ffmpeg do processador.
set -eu

pasta_raiz=$(cd "$(dirname "$0")/.." && pwd)
pasta_videos="$HOME/videos-fiapx"
bytes_do_video_estragado=2000

cd "$pasta_raiz"

if [ -z "$(docker compose ps --status running --quiet processador)" ]; then
    echo "O ambiente nao esta no ar. Suba antes, com: docker compose up --detach --wait --build" >&2
    exit 1
fi

mkdir -p "$pasta_videos"

cp backend/servicos/videos/testes/pontaaponta/testdata/video_um_minuto.mp4 "$pasta_videos/aula.mp4"
head -c "$bytes_do_video_estragado" "$pasta_videos/aula.mp4" >"$pasta_videos/estragado.mp4"
echo 'isto nao e um video' >"$pasta_videos/documento.txt"

echo "Gerando os dois videos longos..."
# Repete 10 vezes um trecho de 59 s: 590 s, logo abaixo do limite de 10 minutos.
docker compose exec -T processador sh -ec '
    pasta=$(mktemp -d)
    trap "rm -r $pasta" EXIT
    ffmpeg -v error -f lavfi -i testsrc=duration=59:size=1920x1080:rate=60 \
        -c:v libx264 -preset ultrafast -pix_fmt yuv420p "$pasta/trecho.mp4"
    ffmpeg -v error -stream_loop 9 -i "$pasta/trecho.mp4" -c copy "$pasta/longo.mp4"
    cat "$pasta/longo.mp4"' </dev/null >"$pasta_videos/longo_1.mp4"
cp "$pasta_videos/longo_1.mp4" "$pasta_videos/longo_2.mp4"

echo "Os arquivos de teste estao em $pasta_videos"
