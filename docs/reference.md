# Reference

All configuration is via environment variables on the Lambda function. Syncret validates them at startup; if any is missing or invalid, it logs an error naming the variable and the function fails to initialize.

At least one action must be configured: target secret update, service redeployment, or both.

---

## Core

| Variable | Required | Default | Description |
|---|---|---|---|
| `SYNCRET_PROVIDER` | Yes | — | Must be `aws`. |
| `SYNCRET_TARGET_SECRET_KEYS` | No* | — | Comma-separated list of fields to copy from source to target secret. Required when `SYNCRET_AWS_TARGET_SECRET_ARN` is set. Use `key` to copy under the same name, or `source_key:target_key` to remap. Spaces around entries are trimmed and empty entries are ignored. Every source key must exist in the source secret, or the update fails. |
| `SYNCRET_LOG_LEVEL` | No | `info` | Log verbosity: `debug`, `info`, `warn`, `error`. Invalid values fail at startup. |
| `SYNCRET_LOG_FORMAT` | No | `json` | Log format: `json` for production, `text` for local development. Invalid values fail at startup. |
| `SYNCRET_INSTANCE_NAME` | No | — | Human-readable name for this Syncret deployment, shown in notifications. Must be a single line of at most 64 characters. |
| `SYNCRET_TIMEZONE` | No | `UTC` | IANA timezone used in notifications, such as `America/Lima` or `America/New_York`. Invalid zones fail at startup. |

**`SYNCRET_TARGET_SECRET_KEYS` examples:**

```bash
# Same field name in source and target
SYNCRET_TARGET_SECRET_KEYS=password

# Remap to a different field name
SYNCRET_TARGET_SECRET_KEYS=password:MB_DB_PASS

# Copy multiple fields
SYNCRET_TARGET_SECRET_KEYS=username,password
```

---

## AWS

| Variable | Required | Default | Description |
|---|---|---|---|
| `SYNCRET_AWS_SECRET_ARN` | Yes | — | Full ARN of the source secret, including its 6-character suffix. The secret ARN in each incoming event must equal it exactly; other events are rejected as failures. |
| `SYNCRET_AWS_REGION` | Yes | — | Region of the Secrets Manager and ECS clients. The source secret, the target secret, and the ECS cluster must be in this region. |
| `SYNCRET_AWS_TARGET_SECRET_ARN` | No* | — | ARN of the secret to update with selected fields from the source secret. Must refer to a different secret than `SYNCRET_AWS_SECRET_ARN` (also checked against the source's partial ARN and name); otherwise Syncret refuses to start, since writing to the source would re-trigger itself. |
| `SYNCRET_AWS_ECS_FORCE_DEPLOY` | No* | `false` | Enable ECS force-new-deployment. Accepts `true`, `True`, `TRUE`, `t`, `T`, `1` and `false`, `False`, `FALSE`, `f`, `F`, `0`; other values fail at startup. |
| `SYNCRET_AWS_ECS_CLUSTER` | If ECS enabled | — | Name of the ECS cluster. |
| `SYNCRET_AWS_ECS_SERVICES` | If ECS enabled | — | Comma-separated list of ECS service names to redeploy. Spaces around names are trimmed and empty entries are ignored. |

\* At least one of `SYNCRET_AWS_TARGET_SECRET_ARN` or `SYNCRET_AWS_ECS_FORCE_DEPLOY=true` must be set.

→ See [Deployment — AWS](deployment/aws.md) for step-by-step setup and full configuration examples.

---

## Notifications

| Variable | Required | Default | Description |
|---|---|---|---|
| `SYNCRET_GCHAT_WEBHOOK` | No | — | Google Chat incoming webhook URL. |
| `SYNCRET_SLACK_WEBHOOK` | No | — | Slack [incoming webhook](https://api.slack.com/messaging/webhooks) URL (`https://hooks.slack.com/services/...`). Slack Workflow Builder webhooks are not supported. |

When a webhook is set, Syncret sends a notification to it after every invocation that reaches the handler — success, skipped, and failure, including rejected events and each Lambda retry. A configuration error at startup sends no notification. Both webhooks can be set at once; they are called one after the other, each with a 5-second timeout. Each URL must be an `https` URL with a host; an invalid URL fails at startup, and the error does not include the URL because it contains credentials.

### Message format

Both channels show the same information, laid out for each one:

- **Slack** — a [Block Kit](https://api.slack.com/block-kit) message: a header with the title, then a body with a colored bar on its left: green for success, red for failure, amber for skipped. The body shows the status and event, the resource fields in two columns, the actions, the error if any, and a small gray footer with the date and the request ID.
- **Google Chat** — a [card](https://developers.google.com/workspace/chat/api/reference/rest/v1/cards): the title and the event in the header, the status in color, the error if any, one labeled line per resource field, an **Actions** section, and the date and request ID at the end.

Push notifications and clients that cannot show the layout display a one-line summary, such as `Syncret — Production: ✅ Success · RotationSucceeded`.

- The title is `Syncret — <SYNCRET_INSTANCE_NAME>`, or `Syncret` when the variable is not set.
- `Account`, `Region`, and the secret names come from the configured ARNs. Target and ECS fields appear only for configured actions.
- The event is `unknown` when the payload could not be parsed. `Event secret` appears only when the event was rejected because it refers to another secret.
- The status is `✅ Success`, `⚠️ Skipped` (for `RotationFailed`), or `❌ Failed`. On failure, the error is a fixed message, such as `Unable to update target secret; see Lambda logs using the request ID`; technical details stay in CloudWatch Logs.
- Values are shown literally: characters such as `<`, `>`, and `&` are escaped for each channel. In Slack, a field longer than the Block Kit limit is shortened and ends with `…`.

Each action line reports one of these outcomes:

| Icon | Line | Meaning |
|---|---|---|
| :white_check_mark: | `Target secret updated` | A new target version was written. |
| :white_check_mark: | `Target secret already up to date` | The target already held the selected values, so nothing was written. Expected when Lambda retries an event. |
| :white_check_mark: | `ECS force-deployment request accepted` | ECS accepted the request for every active service; services that are not `ACTIVE` were skipped. Syncret does not wait for the deployment to stabilize. |
| :x: | `… failed`, `Event rejected by source secret guard` | The step failed; later steps were not attempted. |
| :track_next: | `… skipped` | The event was `RotationFailed`. |
| :track_next: | `… not attempted` | An earlier step failed. |

If a notification fails, Syncret logs a warning (`gchat notification failed` or `slack notification failed`) and keeps the invocation's original result.
