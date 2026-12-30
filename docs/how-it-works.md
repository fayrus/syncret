# How it works

## Design principles

**Event-driven and stateless.** Each Lambda invocation is independent. Syncret reads the event, performs the configured actions, sends notifications, and returns. No polling, no background tasks, no external state.

**Fire-and-forget for service redeployment.** Syncret asks ECS to start a new deployment and does not wait for it to stabilize. Monitoring deployment outcomes is out of scope and would unnecessarily extend execution time.

**Fail fast on configuration.** All environment variables are validated when the function starts. An invalid configuration logs `config: invalid` with an error naming the variable and stops the process, so the Lambda initialization fails before any event is processed. No notification is sent in this case.

**Secret values stay out of logs and notifications.** Syncret logs secret ARNs and field names, never field values. Notifications carry only fixed, sanitized error messages; technical details stay in CloudWatch Logs. If a secret is not valid JSON, the logged error gives only the byte offset where parsing failed, never the content.

---

## Execution flow

```mermaid
flowchart TD
    A[Event delivered] --> B{"Parse event\nsource, eventName, secret ARN"}
    B -->|Invalid| X[Fail]
    B -->|Valid| C{"Event secret is\nSYNCRET_AWS_SECRET_ARN?"}
    C -->|No| Z["Log and ignore\nno notification"]
    C -->|Yes| P{"PutSecretValue that does\nnot set AWSCURRENT?"}
    P -->|Yes| Z
    P -->|No| D{Event name}
    D -->|RotationFailed| W["Log warning\nskip both actions"]
    D -->|"RotationSucceeded\nPutSecretValue"| E{"Target secret\nconfigured?"}
    E -->|Yes| F["Read source secret\nRead target secret\nCopy selected fields"]
    F -->|Error| X
    F --> F2{"Any value\nchanged?"}
    F2 -->|Yes| F3[Write target secret]
    F2 -->|No| G
    F3 -->|Error| X
    F3 --> G
    E -->|No| G{"ECS redeployment\nenabled?"}
    G -->|Yes| H["Force new deployment\nper configured service"]
    H -->|Any service failed| X
    H --> I[Done]
    G -->|No| I
    X --> N["Notify each configured webhook\nGoogle Chat and/or Slack"]
    W --> N
    I --> N
```

The two event types that trigger actions are handled the same way: the target secret is always updated before ECS redeployment is requested, and a failure stops the run, so later actions are not attempted.

After every invocation, including failures, Syncret sends a notification to each configured webhook, except for ignored events (see below). See [Notifications](reference.md#notifications).

### Events

Syncret accepts only events with `source` `aws.secretsmanager`, `detail.eventSource` `secretsmanager.amazonaws.com`, and one of these `detail.eventName` values:

| Event | Secret read from | Result |
|---|---|---|
| `RotationSucceeded` | `detail.additionalEventData.SecretId` | Runs the configured actions |
| `PutSecretValue` | `detail.requestParameters.secretId` | Runs the configured actions |
| `RotationFailed` | `detail.additionalEventData.SecretId` | Logs a warning, skips both actions, and succeeds |

Any other event, such as `UpdateSecret`, fails with `event: unknown eventName`.

Syncret ignores, without reading any secret, an event that:

- refers to another secret. The event must name the secret in `SYNCRET_AWS_SECRET_ARN`: rotation events always carry the full ARN, and `PutSecretValue` carries whatever the caller sent, so the name and the ARN without its 6-character suffix are accepted too.
- is a `PutSecretValue` whose `versionStages` do not include `AWSCURRENT`, such as the `AWSPENDING` version a rotation writes before it finishes. The `RotationSucceeded` that follows triggers the update.

An ignored event is logged (`event ignored: …`), sends no notification, and succeeds, so Lambda does not retry it.

### Target secret update

1. Read the source secret. Its `SecretString` must be a single JSON object; binary secrets, `null`, and trailing data after the object fail.
2. Read the target secret, with the same requirements.
3. For each entry in `SYNCRET_TARGET_SECRET_KEYS`, copy the source field into the target, renaming it when the entry is `source_key:target_key`. A source field that does not exist fails the update. Values are copied as they are, of any JSON type, and numbers keep their exact digits.
4. If every selected value already matches the target, skip the write. Otherwise write the whole target back with `PutSecretValue`. Fields Syncret does not manage are kept.

### ECS redeployment

Syncret describes the configured services in batches of 10, then calls `UpdateService` with `ForceNewDeployment=true` for each service, one at a time:

- A service that is not found in the cluster is reported as an error.
- A service whose status is not `ACTIVE` (for example, `DRAINING`) is skipped with a warning and does not count as a failure.
- A failed request for one service does not stop the others. If any service failed, the run fails after all services have been tried.

### Results and retries

The function returns an error when parsing, reading the source secret, the target update, or any ECS request fails. EventBridge invokes Lambda asynchronously, and by default Lambda retries a failed invocation twice. Retries are safe (see [Idempotency](#idempotency)), and each attempt sends its own notification. A `RotationFailed` event and an ignored event are successful invocations and are not retried.

---

## Internal structure

```
cmd/syncret/       → entrypoint: load config, set up logging and AWS clients, start the Lambda handler
internal/config/   → environment variable loading and validation
internal/event/    → EventBridge payload parser → typed Event
internal/handler/  → orchestration: parse → source secret guard → [target update] → [ECS redeployment] → notifications
internal/aws/      → Secrets Manager and ECS clients
internal/notify/   → notification message and webhook clients: Google Chat, Slack
internal/logctx/   → slog.Logger propagation via context.Context
```

---

## Interfaces

The handler depends on small interfaces instead of AWS SDK types, so its logic is tested without AWS credentials:

```go
type SecretsProvider interface {
    GetSecretString(ctx context.Context, arn string) (string, error)
    MergeAndPutSecret(ctx context.Context, targetARN string, sourceData map[string]any, keys []string) (bool, error)
}

type ComputeProvider interface {
    ForceNewDeployment(ctx context.Context, cluster string, services []string) error
}

type Notifier interface {
    Send(ctx context.Context, p notify.Payload) error
}
```

`MergeAndPutSecret` reports whether it wrote a new version, which the notification shows as "Target secret updated" or "Target secret already up to date".

---

## Idempotency

**Target secret writes** are skipped when the target already holds every selected value. A retry after a partial failure (for example, the target was updated but an ECS request failed) therefore does not create another secret version and proceeds to the remaining steps.

When a write is needed, it uses a `ClientRequestToken` derived from the target secret's current version. If the same event is delivered twice and both invocations run concurrently, they read the same version and produce the same token and value, so Secrets Manager treats the second write as a no-op.

**ECS redeployment** is not deduplicated: each retry requests another deployment. This is safe, because ECS replaces an in-progress deployment with the new one, but services may roll their tasks again.
