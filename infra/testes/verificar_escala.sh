#!/usr/bin/env bash
# Confere a escala automatica no Kubernetes (RF04, RL11, ADR 0023): envia varios videos de uma vez, espera o
# processador chegar ao maximo de replicas, confere que todos os videos terminam em CONCLUIDO e que as replicas
# voltam a uma. Precisa do cluster do infra/subir_kubernetes.sh e leva uns 2 minutos.
set -euo pipefail

readonly endereco_api="http://localhost:8080/api"
readonly quantidade_videos=6
readonly replicas_maximas=3
readonly tempo_maximo_segundos=300

arquivo_video=$(mktemp)
readonly arquivo_video
trap 'rm -f "$arquivo_video"' EXIT

# Um video de 3 min em 1080p, com ruido para o ffmpeg demorar o bastante para a escala aparecer. Codifica
# 15 s e os repete, para gerar rapido
gerar_video() {
    docker run --rm --entrypoint sh fiapx/processador:local -euc '
        ffmpeg -nostdin -v error -f lavfi -i "testsrc2=duration=15:size=1920x1080:rate=30" -vf "noise=alls=12:allf=t" \
            -c:v libx264 -preset ultrafast -b:v 6M -pix_fmt yuv420p /tmp/trecho.mp4
        ffmpeg -nostdin -v error -stream_loop 11 -i /tmp/trecho.mp4 -c copy /tmp/video.mp4
        cat /tmp/video.mp4
    ' >"$arquivo_video"
}

criar_conta() {
    local nome_usuario
    nome_usuario="escala$(date +%s)"
    curl --fail --silent --header 'Content-Type: application/json' \
        --data "{\"nomeUsuario\":\"$nome_usuario\",\"email\":\"$nome_usuario@exemplo.com\",\"senha\":\"$(openssl rand -hex 16)\"}" \
        "$endereco_api/autenticacao/cadastro" | python3 -c 'import json, sys; print(json.load(sys.stdin)["token"])'
}

enviar_videos() {
    local numero processos=()
    for numero in $(seq 1 "$quantidade_videos"); do
        curl --fail --silent --show-error --output /dev/null --header "Authorization: Bearer $token" \
            --form "arquivo=@$arquivo_video;filename=video_$numero.mp4" "$endereco_api/videos" &
        processos+=($!)
    done
    # Um a um: o wait sem argumentos esconderia a falha de um envio
    for numero in "${processos[@]}"; do
        wait "$numero"
    done
}

contar_videos_com_status() {
    local status_procurado="$1"
    curl --fail --silent --header "Authorization: Bearer $token" "$endereco_api/videos" |
        python3 -c 'import json, sys; print(sum(video["status"] == sys.argv[1] for video in json.load(sys.stdin)["videos"]))' "$status_procurado"
}

# Devolve o total e as prontas: um pod que nao cabe na maquina entra no total sem processar nada
contar_replicas() {
    kubectl --context kind-fiapx --namespace fiapx get deployment processador \
        --output jsonpath='{.status.replicas} {.status.readyReplicas}'
}

mostrar_situacao() {
    local replicas_prontas="$1" videos_concluidos="$2"
    echo "$((SECONDS - inicio)) s: $replicas_prontas replicas prontas, $videos_concluidos de $quantidade_videos videos concluidos"
}

acompanhar_ate_voltar_a_uma_replica() {
    local replicas prontas concluidos situacao situacao_anterior=""
    maior_quantidade_replicas=0
    while ((SECONDS - inicio < tempo_maximo_segundos)); do
        read -r replicas prontas <<<"$(contar_replicas)"
        prontas=${prontas:-0}
        concluidos=$(contar_videos_com_status CONCLUIDO)
        situacao="$prontas $concluidos"
        if [[ "$situacao" != "$situacao_anterior" ]]; then
            mostrar_situacao "$prontas" "$concluidos"
            situacao_anterior=$situacao
        fi
        if ((prontas > maior_quantidade_replicas)); then
            maior_quantidade_replicas=$prontas
        fi
        if ((concluidos == quantidade_videos && replicas == 1)); then
            return
        fi
        sleep 2
    done
    echo "FALHOU  depois de $tempo_maximo_segundos s, o processamento ou a volta a uma replica nao terminou" >&2
    exit 1
}

echo "Gerando o video..."
gerar_video
token=$(criar_conta)
echo "Enviando $quantidade_videos videos de uma vez..."
inicio=$SECONDS
enviar_videos
acompanhar_ate_voltar_a_uma_replica
if ((maior_quantidade_replicas != replicas_maximas)); then
    echo "FALHOU  esperava chegar a $replicas_maximas replicas prontas, chegou a $maior_quantidade_replicas" >&2
    exit 1
fi
echo "OK      escalou ate $replicas_maximas replicas, concluiu os $quantidade_videos videos e voltou a uma"
