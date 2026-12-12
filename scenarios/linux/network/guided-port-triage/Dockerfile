# syntax=docker/dockerfile:1
# Environment for linux/network/guided-port-triage. Runs in the hardened
# baseline (non-root, all capabilities dropped, --network none: loopback only).
FROM debian:13-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0

# Debian trixie does not pin package versions across point releases.
# hadolint ignore=DL3008
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      procps \
      psmisc \
      iproute2 \
      socat \
      curl \
      less \
      nano \
      vim-tiny \
 && rm -rf /var/lib/apt/lists/*

RUN useradd --create-home --uid 1000 --shell /bin/bash sev \
 && mkdir -p /etc/phoenix-api /var/lib/ledger /usr/local/lib/phoenix-api \
 && chown -R sev:sev /etc/phoenix-api /var/lib/ledger \
 && chmod 0750 /etc/phoenix-api /var/lib/ledger

COPY --chmod=0755 phoenix-api handle /usr/local/lib/phoenix-api/
COPY --chmod=0755 phoenix-api-ctl /usr/local/bin/phoenix-api-ctl
COPY --chown=sev:sev --chmod=0640 api.conf /etc/phoenix-api/api.conf

USER sev
WORKDIR /home/sev
CMD ["sleep", "infinity"]
