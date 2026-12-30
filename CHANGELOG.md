# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.6.4] - 2026-12-30

### Added

- **Release images are signed** — every published image is signed with cosign and carries a signed SLSA build provenance attestation, both keyless and bound to the publish workflow. The security policy and the Docker Hub page show how to verify an image before copying it to ECR; images up to `v0.6.3` are not signed.

### Changed

- **Notifications no longer have an `Event secret` field or the `Event rejected by source secret guard` action**, since events for other secrets are no longer notified.
- **Workflows are audited with zizmor** — the `Lint (Actions)` check now runs zizmor 1.33.1, pinned in the new `mise.toml`, which also pins the development tools CI uses.

### Fixed

- **`PutSecretValue` works however the secret is named** — CloudTrail records the secret exactly as the caller sent it. Syncret now accepts the name and the ARN without its 6-character suffix, not only the full ARN, so `aws secretsmanager put-secret-value --secret-id my-secret` no longer fails as an event for another secret.
- **Events for other secrets no longer fail and notify three times** — a rule that is not filtered by secret invoked Syncret for every secret in the account, and each event failed, was retried twice by Lambda, and sent a failure notification per attempt. These events are now logged (`event ignored: it refers to another secret`) and succeed, with no notification. The AWS deployment guide now filters both example rules by secret and notes that no CloudTrail trail is needed.
- **A rotation's pending version no longer triggers a run** — the `PutSecretValue` that a rotation writes to `AWSPENDING` before it finishes is ignored; the `RotationSucceeded` that follows triggers the update.
- **Workflows no longer keep the GitHub token after checkout** — every `actions/checkout` sets `persist-credentials: false`, so later steps cannot read the token from `.git/config`. The publish job creates the release tag through the GitHub API instead of pushing it with a write token kept in the checkout.
- **Release tags are created even when a longer version exists** — the publish job looked up the tag by substring, so with `v0.4.10` published it treated `v0.4.1` as existing and skipped it. The lookup now matches the exact tag.

## [0.6.3] - 2026-12-29

### Changed

- **AWS SDK updated** — `aws-sdk-go-v2` 1.51.1, `config` 1.34.2, `service/ecs` 1.109.1, and `service/secretsmanager` 1.53.2.

### Notes

- No changes to Syncret's behavior or configuration.

## [0.6.2] - 2026-12-20

### Fixed

- **Invalid secret JSON no longer leaks a character into the logs** — when the source or target secret is not valid JSON, the error now reports only the byte offset where parsing failed (for example, `invalid JSON at byte offset 13`) instead of quoting the offending character, which was part of the secret.

### Changed

- **AWS SDK updated** — `aws-sdk-go-v2` 1.48.1, `config` 1.33.22, `service/ecs` 1.106.1, and `service/secretsmanager` 1.51.1 (patch releases).

## [0.6.1] - 2026-12-16

### Fixed

- **Go upgraded to 1.27.5** — fixes four standard library vulnerabilities reachable from Syncret: excessive memory use when decoding JSON (`GO-2026-7038`), used to parse events and secrets, and three `net/http` issues (`GO-2026-7049`, `GO-2026-7051`, `GO-2026-7052`), used for outbound calls to AWS, Slack, and Google Chat. Builder image bumped to `golang:1.27.5-alpine`.

### Notes

- No changes to Syncret's behavior or configuration. Workflow scripts no longer pipe into `grep -q`, which newer ShellCheck releases flag (SC2337).

## [0.6.0] - 2026-11-29

### Changed

- **Richer notification layout in Slack and Google Chat** — Slack notifications are now Block Kit messages with a colored status bar, the resource fields in two columns, and a gray footer with the date and request ID; Google Chat notifications are cards with the status in color and one labeled line per field. Push notifications show a one-line summary. The information is the same as before; only the layout changes, so anything that parses the old plain-text message needs updating ([#58](https://github.com/fayrus/syncret/issues/58)).
- **The skip icon shows as an emoji everywhere** — `⏭` in action lines now includes the emoji variation selector, so web clients no longer render it as a small text symbol.

## [0.5.2] - 2026-11-27

### Fixed

- **The Docker Hub page shows the current release** — its ECR copy example and tag table now use the version being published instead of a fixed `v0.5.0`.

### Notes

- No changes to Syncret's behavior or configuration. Tests flagged by SonarQube were simplified without changing what they check ([#54](https://github.com/fayrus/syncret/issues/54)).

## [0.5.1] - 2026-11-27

### Changed

- **Docker Hub page written for operators** — the Docker Hub description now comes from a dedicated page that explains how to copy the image to ECR for Lambda, which tag to use, the minimum configuration, and how the image is secured, and it is refreshed on every release. Previously it was meant to mirror the GitHub README but never updated ([#48](https://github.com/fayrus/syncret/issues/48)).
- **The image reaches Docker Hub only after it passes the security scans** — the publish workflow now builds the image into a run artifact, scans each architecture from it, and pushes it only when both scans pass, keeping the scanned digest. Previously the image was pushed untagged before scanning, so an image that failed the scan stayed on Docker Hub, reachable by digest ([#46](https://github.com/fayrus/syncret/issues/46)).
- **Publishing rejects a version lower than the latest release** — the publish workflow now fails before building unless `VERSION` is in `vX.Y.Z` format and greater than the latest release tag, so `latest` and the minor and major image tags can no longer move backwards ([#44](https://github.com/fayrus/syncret/issues/44)).

### Notes

- No changes to Syncret's behavior or configuration. This release removes unreachable code and strengthens a test ([#50](https://github.com/fayrus/syncret/issues/50)), and is the first image published through the new pipeline: built once, scanned for both architectures, and only then pushed to Docker Hub.

## [0.5.0] - 2026-11-27

### Added

- **Slack notifications** — set `SYNCRET_SLACK_WEBHOOK` to a Slack incoming webhook URL to receive the same notification Syncret sends to Google Chat, after every execution. Google Chat and Slack can be enabled together; a failure in one does not affect the other. The URL is validated at startup like the Google Chat one ([#42](https://github.com/fayrus/syncret/issues/42)).

### Changed

- **Cleaner notification layout** — each action now starts with its status icon instead of a bullet followed by the icon, and `Status:` and `Error:` no longer have a wide gap before the value.

### Fixed

- **Webhook URLs no longer appear in logs** — when a notification could not be sent (for example, a network error or timeout), the warning logged the full webhook URL, including its key and token. The error now omits the URL.

## [0.4.14] - 2026-11-27

### Fixed

- **Invalid Google Chat webhook URLs are caught at startup** — `SYNCRET_GCHAT_WEBHOOK` must now be an `https` URL with a host. Previously a malformed URL was accepted, and every notification then failed with only a warning in the logs ([#40](https://github.com/fayrus/syncret/issues/40)).

### Notes

- If `SYNCRET_GCHAT_WEBHOOK` is set to an invalid URL, the function now fails to start with `config: invalid SYNCRET_GCHAT_WEBHOOK: must be an https URL with a host`, and secrets are not propagated until it is fixed. Correct the URL or unset the variable. The error does not include the URL, because it contains credentials.

## [0.4.13] - 2026-11-27

### Fixed

- **Notifications tell a real target write from a no-op** — when the target secret already holds the selected values, the notification now says `✅ Target secret already up to date` instead of `✅ Target secret updated`, so a retried event no longer looks like a second write ([#38](https://github.com/fayrus/syncret/issues/38)).

## [0.4.12] - 2026-11-26

### Added

- **Continuous vulnerability checks** — every pull request that changes code now runs `govulncheck`, and a daily run on `main` reports vulnerabilities disclosed after a release. Only vulnerabilities in code Syncret actually calls are reported, including the Go standard library for the version in `go.mod` ([#32](https://github.com/fayrus/syncret/issues/32)).

### Changed

- **Go module dependencies upgraded** — `aws-sdk-go-v2/config` 1.33.21, `service/ecs` 1.106.0, plus related indirect AWS SDK modules (`credentials`, `signin`, `sts`).
- **Docs dependencies upgraded** in `docs/requirements.txt` — `mkdocs-material` 9.8.2. Docs-only; no runtime impact.
- **`actions/setup-go` upgraded to v7.1.0** (SHA-pinned) in CI.

## [0.4.11] - 2026-11-22

### Fixed

- **A `null` secret value no longer crashes the handler** — when the target secret holds `null`, Syncret now fails with `secrets: parse target <arn>: not a JSON object` instead of panicking. A `null` source secret reports `handler: parse source secret: not a JSON object` instead of a misleading "source key not found" error ([#30](https://github.com/fayrus/syncret/issues/30)).
- **The published image is the one that passed the security scan, on both architectures** — publishing now builds the image once, scans it with Trivy for `linux/amd64` and `linux/arm64`, and tags that same image only when both scans pass. Previously only an `amd64` build was scanned and the published image was rebuilt separately. The publish summary also records the Chainguard base image digest used ([#28](https://github.com/fayrus/syncret/issues/28)).
- **Images are labeled with their release version** — the `org.opencontainers.image.version` label now carries the release (for example `v0.4.11`) instead of `latest`.

### Changed

- **Trivy upgraded to v0.76.2** in the publish workflow.

## [0.4.10] - 2026-11-22

### Fixed

- **Large integers in secrets are preserved** — numbers are now kept exactly as written in the source and target secrets. Previously, integers above 2^53 (9007199254740992), such as account or user IDs, were silently rounded when the target secret was written, including fields Syncret does not manage. A target write is now skipped only when the selected values match exactly as written, so `1.0` and `1` count as different ([#26](https://github.com/fayrus/syncret/issues/26)).
- **Released image tags can no longer be overwritten** — publishing now fails before the build when the `VERSION` image tag already exists on Docker Hub, or when Docker Hub cannot confirm it does not, so a pinned `vX.Y.Z` image always matches its Git tag. `latest` and the minor and major tags still move forward ([#24](https://github.com/fayrus/syncret/issues/24)).
- **Pull requests that only change documentation are no longer blocked** — the test and lint checks now report as skipped instead of never reporting, so they can be required on `main` without holding up docs-only PRs.
- **Bug reports can name both architectures** — the Architecture field now accepts `arm64`, `amd64`, or both, so a report no longer suggests a problem is limited to one architecture when it is not.

## [0.4.9] - 2026-11-15

### Changed

- **Go module dependencies upgraded** — `aws-sdk-go-v2` 1.48.0, `aws-sdk-go-v2/config` 1.33.18, `service/ecs` 1.105.1, `service/secretsmanager` 1.51.0, plus related indirect AWS SDK modules.

## [0.4.8] - 2026-11-15

### Added

- **Contributing guide, Code of Conduct, and security policy** — the repository now explains how to contribute and how to report vulnerabilities privately.
- **Dependabot version updates** — weekly pull requests now keep Go modules, the Docker base images, GitHub Actions, and the documentation tooling up to date.

### Fixed

- **Go upgraded to 1.27.4** — includes security fixes to the `net/http` package, used for outbound calls to AWS and Google Chat, plus fixes to `crypto/tls` and `net`. Builder image bumped to `golang:1.27.4-alpine`.
- **Bug report template** — the examples now use a current variable name and image tags that are actually published.

## [0.4.7] - 2026-11-01

### Changed

- **CI now enforces Go formatting** — the lint check fails on code that is not formatted with `gofmt`. No runtime behavior or configuration changes ([#15](https://github.com/fayrus/syncret/issues/15)).

## [0.4.6] - 2026-10-31

### Fixed

- **Target secret writes are skipped when values are unchanged** — `MergeAndPutSecret` compares the selected values with the target and skips `PutSecretValue` when nothing changes. Sequential retries after a partial failure (for example, a failed ECS redeployment) no longer create a new target secret version on every attempt; the handler logs `target secret already up to date` and the notification still reports the stage as succeeded ([#13](https://github.com/fayrus/syncret/issues/13)).
- **Reject a target secret that is the source secret** — startup validation now fails when `SYNCRET_AWS_TARGET_SECRET_ARN` refers to the same secret as `SYNCRET_AWS_SECRET_ARN`, by full ARN, partial ARN, or name. Previously each target write emitted a new event for the source and caused a self-triggering update loop ([#11](https://github.com/fayrus/syncret/issues/11)).

### Changed

- **Go module dependencies upgraded** — `aws-sdk-go-v2/config` 1.33.13, `service/ecs` 1.103.1, `service/secretsmanager` 1.50.8, plus related indirect AWS SDK modules.

## [0.4.5] - 2026-10-29

### Fixed

- **Go upgraded to 1.27.3** — resolves CVE-2026-111943 (GO-2026-6809) in `crypto/x509`, reachable through outbound TLS to AWS and Google Chat: `Certificate.Verify` now rejects known compromised intermediate certificates. Builder image bumped to `golang:1.27.3-alpine`.
- **Least-privilege `GITHUB_TOKEN` permissions** in the `ci.yml` (`contents: read`) and `sonarcloud.yml` (`contents: read`, `pull-requests: read`) workflows — resolves CodeQL `actions/missing-workflow-permissions` alerts.

### Changed

- **Go module dependencies upgraded** — `aws-sdk-go-v2` 1.47.5, `config` 1.33.12, `service/ecs` 1.103.0, `service/secretsmanager` 1.50.7, plus related indirect AWS SDK and `smithy-go` modules.
- **Docs dependencies upgraded** in `docs/requirements.txt` — `mkdocs-material` 9.8.0, `markdown` 3.11.2, `python-dateutil` 3.0.0, `platformdirs` 4.14.0, `certifi` 2026.10.23, plus new transitive `tzdata`.
- **GitHub Actions upgraded** (SHA-pinned) — `actions/setup-python` v7.1.0, `docker/login-action` v4.7.0, `github/codeql-action/upload-sarif` v4.39.1, `SonarSource/sonarqube-scan-action` v8.4.0.
- **Trivy pinned to v0.76.1** in the publish workflow — `trivy-action` v0.36.0 installs Trivy v0.70.0 by default; v0.76.1 is built with Go 1.27.3 and ships the eMudhra CA distrust mitigation.

## [0.4.4] - 2026-10-18

### Fixed

- **Docs dependencies upgraded** in `docs/requirements.txt` — `urllib3` 2.8.0 resolves three Dependabot alerts (unbounded chunk-size buffering and ignored HTTPS proxy TLS configuration, both high; infinite loop in chunked deflate streaming, medium) and `mkdocs-material` 9.7.7 resolves a DOM XSS in search suggestions (medium). Docs-only dependencies; no runtime impact.
- **Published images now report their real version** — the publish workflow passes `VERSION` as a Docker build arg; previously images were built with the default `dev`, so the startup log showed `version=dev`.
- **`docker/setup-qemu-action` upgraded to v4.4.0** in the publish workflow — removes the spurious `Failed to save: Unable to reserve cache` warning caused by a minification bug in v4.1.0 ([docker/setup-qemu-action#306](https://github.com/docker/setup-qemu-action/issues/306)).

### Changed

- **GitHub Actions upgraded** (SHA-pinned) — `actions/checkout` v7.0.1, `actions/setup-go` v7, `actions/setup-python` v7, `docker/build-push-action` v7.4.0, `docker/login-action` v4.6.0, `docker/metadata-action` v6.2.0, `docker/setup-buildx-action` v4.4.1, `github/codeql-action/upload-sarif` v4.39.0, `golangci/golangci-lint-action` v9.3.0, `SonarSource/sonarqube-scan-action` v8.3.0, `SonarSource/sonarqube-quality-gate-action` v1.2.1.
- **CI runners pinned to `ubuntu-24.04`** instead of `ubuntu-latest`, so runner image upgrades (e.g., Ubuntu 26.04) are adopted deliberately.
- **golangci-lint pinned to v2.15.0** instead of `latest`, so new linter releases cannot break CI unexpectedly.
- **Workflow, job, and step names refreshed with icons**; the `CI` workflow is now `🧪 PR Checks`. Jobs used as required status checks (`Lint (Actions)`, `Tests (Go)`, `Lint (Go)`) keep their names.

## [0.4.3] - 2026-10-18

### Fixed

- **Go upgraded to 1.27.2** — resolves 8 reachable stdlib vulnerabilities reported by `govulncheck` in `net/http`, `net/http/internal/http2`, `net/textproto`, and `crypto/tls` (GO-2026-6603, GO-2026-6605, GO-2026-6607, GO-2026-6608, GO-2026-6610, GO-2026-6611, GO-2026-6613, GO-2026-6617). Builder image pinned to `golang:1.27.2-alpine` so cached or stale `1.27` tags cannot produce a binary built with an older toolchain.

### Changed

- **Go module dependencies upgraded** — `aws-lambda-go` 1.55.1, `aws-sdk-go-v2` 1.47.3, `config` 1.33.9, `service/ecs` 1.100.3, `service/secretsmanager` 1.50.4, plus related indirect AWS SDK and `smithy-go` modules.

## [0.4.2] - 2026-08-23

### Fixed

- **`pymdown-extensions` upgraded to 11.0.2** in `docs/requirements.txt` — resolves two Dependabot alerts: a ReDoS in inline processors (high) and a path-traversal in the `b64` extension (medium). Docs-only dependency; no runtime impact.

## [0.4.1] - 2026-08-23

### Fixed

- **Go upgraded to 1.27.0** — resolves stdlib CVEs flagged by Docker Hub image scanning; base builder image bumped to `golang:1.27-alpine` to match the Chainguard toolchain version.

## [0.4.0] - 2026-06-30

### Added

- **`SYNCRET_INSTANCE_NAME`** — optional human-readable label for the deployment, shown in notification headers (e.g., `*Syncret — Production*`). Must be a single line of at most 64 characters.
- **`SYNCRET_TIMEZONE`** — optional IANA timezone for notification timestamps (e.g., `America/Lima`). Defaults to `UTC`. Invalid zones fail at startup. Timezone data is embedded in the binary via `time/tzdata` for Lambda environments.
- **Enriched GChat notifications** — messages now include AWS account ID, region, source and target secret names (extracted from ARNs), ECS cluster and services, Lambda request ID, and a localized timestamp. Each pipeline stage (target secret update, ECS force-deployment) is reported individually with its outcome (succeeded, failed, skipped, or not attempted). Errors shown in notifications are sanitized; raw details remain in CloudWatch Logs.

## [0.3.0] - 2026-06-19

### Added

- **Google Chat notifications** — optional `SYNCRET_GCHAT_WEBHOOK` variable. When set, Syncret sends a notification after every execution (success and failure) with the event type, secret ARN, actions taken, status, and error message on failure. Notification failures are logged as warnings and do not affect the Lambda return value.

## [0.2.0] - 2026-06-19

### Added

- **`SYNCRET_PROVIDER`** — required variable that selects the cloud provider. Currently only `aws` is supported; unsupported values fail at startup.

### Changed

- **Breaking: environment variable renames** — all provider-specific variables now carry an explicit cloud prefix to clearly separate provider namespaces:
  - `SYNCRET_SECRET_ARN` → `SYNCRET_AWS_SECRET_ARN`
  - `SYNCRET_TARGET_SECRET_ARN` → `SYNCRET_AWS_TARGET_SECRET_ARN`
  - `SYNCRET_ECS_FORCE_DEPLOY` → `SYNCRET_AWS_ECS_FORCE_DEPLOY`
  - `SYNCRET_ECS_CLUSTER` → `SYNCRET_AWS_ECS_CLUSTER`
  - `SYNCRET_ECS_SERVICES` → `SYNCRET_AWS_ECS_SERVICES`
  - `SYNCRET_TARGET_SECRET_KEYS`, `SYNCRET_AWS_REGION`, `SYNCRET_LOG_LEVEL`, `SYNCRET_LOG_FORMAT` — unchanged
- **Documentation restructure** — docs are now cloud-agnostic at the top level; provider-specific content lives under `Deployment — AWS`; `Configuration` page renamed to `Reference` with sections per provider

## [0.1.0] - 2026-06-15

### Added

- **Lambda handler** triggered by EventBridge CloudTrail rules scoped to `aws.secretsmanager` events
- **Event parsing** for three event names, with ARN extraction per event type:
  - `RotationSucceeded` — ARN read from `detail.additionalEventData.SecretId`
  - `PutSecretValue` — ARN read from `detail.requestParameters.secretId`
  - `RotationFailed` — logs a warning and exits cleanly; no AWS calls are made
- **Event source guard** — rejects payloads with an unexpected `source` or `eventSource` before any AWS API call
- **ARN guard** — rejects events whose secret ARN does not match `SYNCRET_SECRET_ARN`
- **Target secret update** — reads the source secret and merges selected fields into a target secret (`SYNCRET_TARGET_SECRET_ARN`, `SYNCRET_TARGET_SECRET_KEYS`); key specs support `src:dst` remapping (e.g., `password:DB_PASS`); optional when ECS force deployment is configured
- **Idempotent secret writes** — `ClientRequestToken` is a UUID derived via SHA-256 from the target secret's current `VersionId`, so concurrent invocations processing the same rotation event produce the same token and the second write is a no-op
- **ECS force-new-deployment** — calls `UpdateService` with `ForceNewDeployment=true` for each service in `SYNCRET_ECS_SERVICES`; `DescribeServices` is batched in groups of 10 to respect the AWS API limit; inactive services are skipped with a warning; services not found in the cluster return an error; optional when target secret update is configured
- **Startup validation** — fails fast if `SYNCRET_SECRET_ARN` or `SYNCRET_AWS_REGION` are missing, if `SYNCRET_TARGET_SECRET_ARN` is set without `SYNCRET_TARGET_SECRET_KEYS`, or if neither flow is configured
- **Structured logging** via `log/slog`; `request_id` (Lambda `AwsRequestID`) is attached to every log line; level and format are configurable via `SYNCRET_LOG_LEVEL` (debug/info/warn/error, default: info) and `SYNCRET_LOG_FORMAT` (json/text, default: json); invalid values fail at startup
- **Chainguard static base image** — `cgr.dev/chainguard/static`; no shell, no package manager, minimal attack surface
- **Multi-arch container** — supports `linux/amd64` and `linux/arm64`; ARM64 (Graviton) preferred for lower cost and better performance-per-watt
- **Build-time version embedding** — version string injected via `-ldflags` and logged at startup

[Unreleased]: https://github.com/fayrus/syncret/compare/v0.6.4...HEAD
[0.6.4]: https://github.com/fayrus/syncret/compare/v0.6.3...v0.6.4
[0.6.3]: https://github.com/fayrus/syncret/compare/v0.6.2...v0.6.3
[0.6.2]: https://github.com/fayrus/syncret/compare/v0.6.1...v0.6.2
[0.6.1]: https://github.com/fayrus/syncret/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/fayrus/syncret/compare/v0.5.2...v0.6.0
[0.5.2]: https://github.com/fayrus/syncret/compare/v0.5.1...v0.5.2
[0.5.1]: https://github.com/fayrus/syncret/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/fayrus/syncret/compare/v0.4.14...v0.5.0
[0.4.14]: https://github.com/fayrus/syncret/compare/v0.4.13...v0.4.14
[0.4.13]: https://github.com/fayrus/syncret/compare/v0.4.12...v0.4.13
[0.4.12]: https://github.com/fayrus/syncret/compare/v0.4.11...v0.4.12
[0.4.11]: https://github.com/fayrus/syncret/compare/v0.4.10...v0.4.11
[0.4.10]: https://github.com/fayrus/syncret/compare/v0.4.9...v0.4.10
[0.4.9]: https://github.com/fayrus/syncret/compare/v0.4.8...v0.4.9
[0.4.8]: https://github.com/fayrus/syncret/compare/v0.4.7...v0.4.8
[0.4.7]: https://github.com/fayrus/syncret/compare/v0.4.6...v0.4.7
[0.4.6]: https://github.com/fayrus/syncret/compare/v0.4.5...v0.4.6
[0.4.5]: https://github.com/fayrus/syncret/compare/v0.4.4...v0.4.5
[0.4.4]: https://github.com/fayrus/syncret/compare/v0.4.3...v0.4.4
[0.4.3]: https://github.com/fayrus/syncret/compare/v0.4.2...v0.4.3
[0.4.2]: https://github.com/fayrus/syncret/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/fayrus/syncret/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/fayrus/syncret/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/fayrus/syncret/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/fayrus/syncret/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/fayrus/syncret/releases/tag/v0.1.0
