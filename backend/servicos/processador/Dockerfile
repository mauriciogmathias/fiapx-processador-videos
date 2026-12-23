# Imagem do processador de videos. O contexto do build e a pasta backend:
#   docker build -f backend/servicos/processador/Dockerfile backend
# O Go compila direto para a arquitetura de destino (amd64 ou arm64), sem emulacao.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.25 AS construcao
ARG TARGETOS
ARG TARGETARCH
# Sem o go.work: o go.mod do servico aponta para o modulo compartilhado com replace.
ENV GOWORK=off CGO_ENABLED=0
WORKDIR /codigo/servicos/processador
COPY compartilhado/go.mod compartilhado/go.sum /codigo/compartilhado/
COPY servicos/processador/go.mod servicos/processador/go.sum ./
RUN go mod download
COPY compartilhado/ /codigo/compartilhado/
COPY servicos/processador/ ./
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /saida/processador ./cmd/processador

FROM alpine:3.25
# Versao 9.1 com qualquer revisao do Alpine: a revisao antiga sai do repositorio quando sai uma nova.
RUN apk add --no-cache "ffmpeg~9.1"
# Uid e gid numericos e fixos: o Kubernetes so confirma o runAsNonRoot com um USER numerico.
RUN addgroup -S -g 10001 fiapx && adduser -S -u 10001 -G fiapx -H -s /sbin/nologin fiapx
COPY --from=construcao /saida/processador /usr/local/bin/processador
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/processador"]
