# OpenSSF Best Practices Evidence Map

This document maps each self-attested [OpenSSF Best Practices](https://www.bestpractices.dev/projects/17684) criterion for `sevzero` to the repository file, workflow step, or repository setting that proves it.

`go run ./hack/tools/evidencecheck` parses the table below on every pull request in `.github/workflows/ci.yml`, verifying that every referenced evidence file exists and that key automated gates (`MIN_COVERAGE`, `cosign`, SLSA build provenance, DCO, and `govulncheck`) remain wired in `Makefile`, `.github/workflows/ci.yml`, and `.github/workflows/release.yml`.

## Criteria Evidence Table

| Criterion | Category | Evidence paths | Proving mechanism |
|---|---|---|---|
| `description_good` | Basics | `README.md` | Project overview, install options, and usage examples |
| `license_location` | Basics | `LICENSE` | Apache-2.0 license text at repository root |
| `contribution` | Basics | `CONTRIBUTING.md` | Contribution workflow, originality rule, and pull request checklist |
| `contribution_requirements` | Basics | `CONTRIBUTING.md`, `.github/PULL_REQUEST_TEMPLATE.md` | Pull request requirements and checklist |
| `code_of_conduct` | Basics | `CODE_OF_CONDUCT.md` | Contributor Covenant v2.1 with enforcement contact |
| `governance` | Basics | `GOVERNANCE.md`, `.github/CODEOWNERS` | Maintainer roles, decision model, and bus-factor co-maintainers |
| `dco` | Basics | `CONTRIBUTING.md`, `.github/workflows/ci.yml` | DCO 1.1 policy and PR `Signed-off-by:` CI check |
| `documentation_architecture` | Basics | `docs/architecture.md` | System architecture, runtime flow, and security boundaries |
| `release_notes` | Change Control | `CHANGELOG.md` | Keep a Changelog entries per release |
| `release_notes_vulns` | Change Control | `CHANGELOG.md`, `SECURITY.md` | Security sections in release notes and advisory disclosure process |
| `version_unique` | Change Control | `.github/workflows/release.yml`, `Makefile` | Semantic `v*` git tags embedded via `-X main.version` |
| `bug_reporting_process` | Reporting | `.github/ISSUE_TEMPLATE/config.yml`, `.github/ISSUE_TEMPLATE/shortcut_passed.yml` | Structured GitHub issue templates and Discussions link |
| `vulnerability_report_process` | Reporting | `SECURITY.md` | GitHub Private Vulnerability Reporting link and reporting instructions |
| `vulnerability_response_process` | Reporting | `SECURITY.md` | Documented 72h acknowledgement, private triage, and coordinated disclosure |
| `vulnerability_report_credit` | Reporting | `SECURITY.md` | Reporter credit policy in advisories and release notes |
| `build_standard_variables` | Quality | `Makefile` | Standard `GOFLAGS`, `LDFLAGS`, `PREFIX`, and `DESTDIR` support |
| `coding_standards` | Quality | `CONTRIBUTING.md`, `.golangci.yml` | Written Go, Bash, Dockerfile, and GitHub Actions coding standards |
| `coding_standards_enforced` | Quality | `Makefile`, `.golangci.yml`, `.github/workflows/ci.yml` | Automated `gofmt`, `go vet`, `golangci-lint`, `shellcheck`, `hadolint`, `actionlint`, `workflowcheck`, and `zizmor` |
| `test_policy_mandated` | Quality | `CONTRIBUTING.md`, `.github/PULL_REQUEST_TEMPLATE.md` | Mandatory automated tests for new features and bug fixes |
| `regression_tests_added50` | Quality | `CONTRIBUTING.md`, `hack/offline-checks/run.sh` | Regression test requirement and offline grader regression suites |
| `test_statement_coverage80` | Quality | `Makefile`, `.github/workflows/ci.yml` | `MIN_COVERAGE ?= 80.0` enforced by `make coverage` on every push and PR |
| `automated_integration_testing` | Quality | `.github/workflows/ci.yml`, `hack/smoke/fresh-install.sh` | Live Docker hardening tests (`TestContainerIsHardened`), offline checks, and `sev validate` matrix |
| `assurance_case` | Security | `SECURITY.md`, `internal/policy/policy.go` | Documented assurance case backed by container isolation unit and Docker tests |
| `security_review` | Security | `SECURITY.md`, `docs/factory.md` | Security review scope and deterministic `factoryguard` boundaries |
| `signed_releases` | Security | `.github/workflows/release.yml`, `packaging/oci/Dockerfile` | Keyless Sigstore `cosign` signatures (`*.sigstore.json`) and signed OCI digests |
| `slsa_provenance` | Security | `.github/workflows/release.yml` | SLSA build provenance via `actions/attest-build-provenance` (`*.intoto.jsonl` and OCI registry) |
| `static_analysis` | Analysis | `.github/workflows/codeql.yml`, `.github/workflows/ci.yml` | CodeQL SAST, `golangci-lint`, `govulncheck`, `actionlint`, `workflowcheck`, and `zizmor` |
| `dynamic_analysis` | Analysis | `internal/quiz/quiz_fuzz_test.go`, `internal/scenario/scenario_fuzz_test.go`, `.github/workflows/ci.yml` | Go `-race` detector across all tests and native `FuzzLoad` targets |
| `dependency_updates` | Analysis | `.github/dependabot.yml`, `.github/workflows/scorecard.yml`, `.github/workflows/scorecard-gate.yml`, `.github/scorecard-baseline.json` | Weekly Dependabot updates, OpenSSF Scorecard publishing, and regression gate |
