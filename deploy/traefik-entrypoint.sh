#!/bin/sh
set -eu

set -- /usr/local/bin/traefik \
  --providers.docker=true \
  --providers.docker.exposedbydefault=false \
  --providers.docker.network=docker-paas \
  --providers.file.directory=/etc/traefik/dynamic \
  --providers.file.watch=true \
  --entrypoints.web.address=:80 \
  --entrypoints.websecure.address=:443 \
  --entrypoints.web.http.redirections.entryPoint.to=websecure \
  --entrypoints.web.http.redirections.entryPoint.scheme=https

if [ -n "${ACME_EMAIL:-}" ]; then
  set -- "$@" \
    --certificatesresolvers.letsencrypt.acme.email="${ACME_EMAIL}" \
    --certificatesresolvers.letsencrypt.acme.storage=/letsencrypt/acme.json \
    --certificatesresolvers.letsencrypt.acme.httpchallenge=true \
    --certificatesresolvers.letsencrypt.acme.httpchallenge.entrypoint=web
fi

exec "$@"
