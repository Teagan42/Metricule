# syntax=docker/dockerfile:1

# Seerr with Metricule in the same container. The exporter reads db.sqlite3
# through Seerr's own volume, so a single-attach volume (an RBD image, for
# example) is never mapped twice. Build with examples/ as the context:
#
#   docker build -f examples/seerr/Dockerfile -t seerr-metricule examples
ARG SEERR_VERSION=latest
ARG METRICULE_VERSION=0.10.1

FROM ghcr.io/teagan42/metricule:${METRICULE_VERSION} AS metricule

FROM ghcr.io/seerr-team/seerr:${SEERR_VERSION}

COPY --from=metricule /usr/local/bin/metricule /usr/local/bin/metricule
COPY --chmod=0755 wrapper/with-metricule.sh /usr/local/bin/with-metricule
COPY seerr/metricule.yaml /etc/metricule/metricule.yaml

ENV METRICULE_CONFIG=/etc/metricule/metricule.yaml \
    METRICULE_DATABASE=/app/config/db/db.sqlite3

EXPOSE 9714

# The image runs as node, the database owner, so Metricule does too.
ENTRYPOINT ["/usr/local/bin/with-metricule", "docker-entrypoint.sh"]
# Setting ENTRYPOINT clears the inherited CMD, so restate Seerr's.
CMD ["npm", "start"]
