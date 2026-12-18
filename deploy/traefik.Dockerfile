FROM traefik:v3.6.2
COPY deploy/traefik-entrypoint.sh /usr/local/bin/traefik-entrypoint.sh
RUN chmod 755 /usr/local/bin/traefik-entrypoint.sh
EXPOSE 80 443
ENTRYPOINT ["/usr/local/bin/traefik-entrypoint.sh"]
