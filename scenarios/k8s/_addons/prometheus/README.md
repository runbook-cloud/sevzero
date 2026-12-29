# Prometheus add-on

Standalone minimal Prometheus (`v3.17.0`) and optional Alertmanager (`v0.35.1`) shared by observability and progressive-delivery scenarios (Apache-2.0). Avoids `kube-prometheus-stack` and CRDs to fit inside kind's 4 GiB Docker memory floor and 5-minute setup budget (~25-45s startup, ~80-160 MiB RSS).

| File | Contents | Origin |
|---|---|---|
| `00-namespace.yaml` | `Namespace/monitoring`. | sevzero standalone manifest. sha256: `1eda51703524a4d4d5b2ae517279c282a3dfd259e8954086dd083062589e6797` |
| `10-prometheus.yaml` | Prometheus v3.17.0: ServiceAccount, minimal read-only RBAC, default `ConfigMap/prometheus-config`, `Deployment/prometheus` (`emptyDir`, 2h TSDB retention, `--web.enable-lifecycle`, `64Mi`/`256Mi`), `Service/prometheus` (9090). | [prometheus v3.17.0](https://github.com/prometheus/prometheus/releases/tag/v3.17.0) ([docs](https://prometheus.io/docs/prometheus/latest/)). sha256: `7eec9dc17834724ff27370a62bc9ffdc5fe2eddb0ec9c4a72625aa1543ae60e4` |
| `20-alertmanager.yaml` | Alertmanager v0.35.1 (optional): default `ConfigMap/alertmanager-config`, `Deployment/alertmanager` (`emptyDir`, single-replica `--cluster.listen-address=`, `32Mi`/`128Mi`), `Service/alertmanager` (9093). | [alertmanager v0.35.1](https://github.com/prometheus/alertmanager/releases/tag/v0.35.1) ([docs](https://prometheus.io/docs/alerting/latest/alertmanager/)). sha256: `e4e022e90f58d20fe27aae0d6e472eb32712657dc8dfba32f4987cdfe8c4a20d` |
| `install.sh` | `install_prometheus`: applies manifests and waits for Deployment rollouts in `monitoring`. Pass `--with-alertmanager` to include Alertmanager. | sevzero |

Pinned multi-arch (`linux/amd64`, `linux/arm64`) images from Quay.io:

- `quay.io/prometheus/prometheus:v3.17.0@sha256:6f3b8b7ead4fb2d146b89503b5d244ee51dfa58316badee0fabbbca78c141438`
- `quay.io/prometheus/alertmanager:v0.35.1@sha256:03d4e362b9948eee910802ddac55f9175b320862a2de1fdef5206c3213875a09`

To upgrade, update the image tags and verified multi-arch manifest list digests in `10-prometheus.yaml` and `20-alertmanager.yaml`, refresh the sha256 checksums above, and run `sev validate` on all scenarios sourcing `install.sh`.

## What a scenario gets

- `Namespace/monitoring` with `Deployment/prometheus` and `Service/prometheus` (`http://prometheus.monitoring.svc.cluster.local:9090`), `--storage.tsdb.retention.time=2h`, `--web.enable-lifecycle`, and read-only RBAC for Kubernetes service discovery.
- When `--with-alertmanager` is passed: `Deployment/alertmanager` and `Service/alertmanager` (`http://alertmanager.monitoring.svc.cluster.local:9093`).
- Scenarios customize scrape/rule/routing config by replacing `ConfigMap/prometheus-config` and `ConfigMap/alertmanager-config` in `monitoring` and reloading or restarting the Deployments.

## Usage

`setup.sh` (after defining `k`, `budget`, `mark`, `die`):

```bash
ADDON="$SEV_SCENARIO_DIR/../../_addons/prometheus"
[ -f "$ADDON/install.sh" ] || die "the prometheus add-on is not at $ADDON"
# shellcheck source=/dev/null
. "$ADDON/install.sh"
install_prometheus "$ADDON" --with-alertmanager
```

Scenarios live at `<root>/k8s/<topic>/<name>`, so `../../_addons` resolves to `<root>/k8s/_addons`. Install takes ~25-45s of the 5m `setup.sh` budget. Scenario checks treat the add-on Deployments and Services in `monitoring` as collateral.
