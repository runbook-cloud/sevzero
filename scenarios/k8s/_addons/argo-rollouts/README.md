# Argo Rollouts add-on

Vendored Argo Rollouts (`argoproj.io/v1alpha1`) progressive delivery controller shared by canary, blue-green, and automated analysis scenarios (Apache-2.0).

| File | Contents | Origin |
|---|---|---|
| `00-namespace.yaml` | `Namespace/argo-rollouts`. | sevzero |
| `10-argo-rollouts.yaml` | Argo Rollouts v1.11.0: CRDs (`rollouts`, `analysistemplates`, `clusteranalysistemplates`, `analysisruns`, `experiments`), ServiceAccount, RBAC, ConfigMap, Secret, metrics Service, and `Deployment/argo-rollouts`. | `install.yaml` from [v1.11.0](https://github.com/argoproj/argo-rollouts/releases/tag/v1.11.0), verbatim below provenance header. sha256: `8ba1b15e22b4d1a38b12893af295fa803a925ac456aac8dda97f7149fdddcffc` |
| `install.sh` | `install_argo_rollouts`: creates namespace, applies CRDs and controller via `--server-side --force-conflicts`, pins multi-arch image digest, sets lean resource bounds (`64Mi`/`256Mi`), and waits for CRDs and controller readiness. | sevzero |

Uses multi-arch (`linux/amd64`, `linux/arm64`) `quay.io/argoproj/argo-rollouts:v1.11.0@sha256:33929dffd2f74bb328e16b0575c821a5afcee0c032465145b6ffd2ba491212fb`. Never hand-edit `10-argo-rollouts.yaml`. To upgrade, replace it from the new upstream release tag, update the provenance header, digest pin in `install.sh`, and checksum here, and run `sev validate` on all scenarios sourcing `install.sh`.

## What a scenario gets

- `Deployment/argo-rollouts` in namespace `argo-rollouts` (digest-pinned `v1.11.0`, `64Mi` memory request / `256Mi` limit).
- Established CRDs: `rollouts.argoproj.io`, `analysistemplates.argoproj.io`, `clusteranalysistemplates.argoproj.io`, `analysisruns.argoproj.io`, and `experiments.argoproj.io`.
- Self-contained progressive delivery and web-provider metric analysis without requiring Prometheus or the host `kubectl-argo-rollouts` plugin.

## Usage

`setup.sh` (after defining `k`, `budget`, `mark`, `die`):

```bash
ADDON="$SEV_SCENARIO_DIR/../../_addons/argo-rollouts"
[ -f "$ADDON/install.sh" ] || die "the argo-rollouts add-on is not at $ADDON"
# shellcheck source=/dev/null
. "$ADDON/install.sh"
install_argo_rollouts "$ADDON"
```

Scenarios live at `<root>/k8s/<topic>/<name>`, so `../../_addons` resolves to `<root>/k8s/_addons`. Install takes ~30-50s of the 5m `setup.sh` budget. `checks.yaml` / `check.sh` treats `Namespace/argo-rollouts`, `Deployment/argo-rollouts`, and the `argoproj.io` CRDs as collateral.
