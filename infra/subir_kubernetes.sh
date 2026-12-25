#!/usr/bin/env bash
# Sobe o sistema inteiro num cluster kind local, com a escala automatica do processador (RL11, ADR 0023).
# Rode de novo depois de mudar o codigo ou os manifestos. Se uma senha do .env mudar, apague o cluster antes,
# porque os volumes guardam as antigas. Para apagar tudo, inclusive os dados:
#   kind delete cluster --name fiapx
set -euo pipefail

cd "$(dirname "$0")/.."

readonly nome_cluster=fiapx
readonly versao_keda=2.21.2
readonly servicos=(autenticacao videos processador notificacao pagina)

# Sempre com o contexto explicito, para nunca mexer em outro cluster configurado na maquina
kubectl_local() {
    kubectl --context "kind-$nome_cluster" "$@"
}

conferir_ambiente() {
    local comando
    for comando in docker kind kubectl; do
        if ! command -v "$comando" >/dev/null; then
            echo "Instale o $comando para continuar." >&2
            exit 1
        fi
    done
    if [[ ! -f .env ]]; then
        echo "Crie o .env antes: infra/criar_arquivo_env.sh" >&2
        exit 1
    fi
    if [[ -n "$(docker compose ps --quiet)" ]]; then
        echo "O compose usa a mesma porta 8080. Pare-o antes, sem perder os dados: docker compose stop" >&2
        exit 1
    fi
}

criar_cluster() {
    if ! kind get clusters --quiet | grep -qx "$nome_cluster"; then
        kind create cluster --config infra/kubernetes/kind.yaml --wait 2m
    fi
}

instalar_keda() {
    kubectl_local apply --server-side --filename \
        "https://github.com/kedacore/keda/releases/download/v$versao_keda/keda-$versao_keda.yaml" >/dev/null
    kubectl_local wait --namespace keda --for=condition=Available deployment --all --timeout 5m
}

carregar_imagens() {
    docker compose build --quiet "${servicos[@]/pagina/nginx}"
    local imagens=("${servicos[@]/#/fiapx/}")
    kind load docker-image --name "$nome_cluster" "${imagens[@]/%/:local}"
}

aplicar_manifestos() {
    local ja_existia=nao
    if kubectl_local get deployment --namespace fiapx videos >/dev/null 2>&1; then
        ja_existia=sim
    fi
    kubectl kustomize --load-restrictor LoadRestrictionsNone infra/kubernetes | kubectl_local apply --filename -
    # A tag das imagens e sempre a mesma: sem reiniciar, os pods seguiriam com o codigo antigo
    if [[ "$ja_existia" == sim ]]; then
        kubectl_local rollout restart --namespace fiapx "${servicos[@]/#/deployment/}"
    fi
}

esperar_tudo_no_ar() {
    local recurso
    for recurso in $(kubectl_local get statefulset,deployment --namespace fiapx --output name); do
        kubectl_local rollout status --namespace fiapx "$recurso" --timeout 10m
    done
    kubectl_local wait --namespace fiapx --for=condition=Ready scaledobject/processador --timeout 2m
}

conferir_ambiente
criar_cluster
instalar_keda
carregar_imagens
aplicar_manifestos
esperar_tudo_no_ar
echo "Pronto: http://localhost:8080. Para ver os e-mails e os paineis, veja a secao Kubernetes do README."
