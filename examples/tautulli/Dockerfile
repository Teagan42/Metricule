# syntax=docker/dockerfile:1

# Tautulli with Metricule in the same container. The exporter reads tautulli.db
# through Tautulli's own volume, so a single-attach volume (an RBD image, for
# example) is never mapped twice. Build with examples/ as the context:
#
#   docker build -f examples/tautulli/Dockerfile -t tautulli-metricule examples
ARG TAUTULLI_VERSION=latest
ARG METRICULE_VERSION=0.10.1

FROM ghcr.io/teagan42/metricule:${METRICULE_VERSION} AS metricule

FROM tautulli/tautulli:${TAUTULLI_VERSION}

COPY --from=metricule /usr/local/bin/metricule /usr/local/bin/metricule
COPY --chmod=0755 wrapper/with-metricule.sh /usr/local/bin/with-metricule
COPY tautulli/metricule.yaml /etc/metricule/metricule.yaml

ENV METRICULE_CONFIG=/etc/metricule/metricule.yaml \
    METRICULE_DATABASE=/config/tautulli.db

EXPOSE 9713

# start.sh still applies PUID/PGID and drops Tautulli to its user with gosu.
ENTRYPOINT ["/usr/local/bin/with-metricule", "./start.sh"]
# Setting ENTRYPOINT clears the inherited CMD, so restate Tautulli's.
CMD ["python", "Tautulli.py", "--datadir", "/config"]
