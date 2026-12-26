# Imagem do nginx com a pagina dentro. O contexto do build e a raiz do repositorio:
#   docker build -f infra/proxy/Dockerfile .
FROM nginx:1.30.9-alpine
# Sem root: o usuario nginx precisa gravar a configuracao gerada do modelo, o cache e o arquivo do pid.
# As paginas de exemplo da imagem oficial saem: so a nossa e publicada
RUN chown -R nginx:nginx /etc/nginx/conf.d /var/cache/nginx /run \
    && sed -i '/^user /d' /etc/nginx/nginx.conf \
    && rm /usr/share/nginx/html/*
COPY infra/proxy/default.conf.template /etc/nginx/templates/default.conf.template
COPY frontend/pagina/ /usr/share/nginx/html/
# A imagem oficial descobre o DNS do container e o coloca em NGINX_LOCAL_RESOLVERS, que o modelo usa
ENV NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1
# Os nomes do compose; o Kubernetes os troca pelos nomes completos do DNS do cluster
ENV ENDERECO_AUTENTICACAO=autenticacao:8080 ENDERECO_VIDEOS=videos:8080
# Uid e gid do usuario nginx: o Kubernetes so confirma o runAsNonRoot com um USER numerico
USER 101:101
EXPOSE 8080
