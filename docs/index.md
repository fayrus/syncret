# Syncret

Syncret reacts to AWS Secrets Manager rotation and change events and automates two follow-up actions: copying selected fields from the changed secret into a target secret, and forcing ECS services to redeploy with the latest values. It runs as an AWS Lambda function triggered by EventBridge and can notify Google Chat or Slack after every run.

Each action is independently optional — at least one must be configured.

---

## Use cases

### Database rotation

A managed database secret rotates on a schedule. Syncret copies the new credentials into an application secret so dependent services always have the current password. Service redeployment is optional — enable it when services read the secret only at startup.

```mermaid
flowchart TD
    A[Database secret rotates] --> B["EventBridge rule\nRotationSucceeded"]
    B --> C[Syncret]
    C --> D["Update target secret\nSYNCRET_TARGET_SECRET_KEYS"]
    C --> E["Force ECS redeployment\n— optional —"]
```

### App settings

An operator stores a new value in an application secret with `PutSecretValue`. Syncret forces ECS services to redeploy so they pick up the new values. Updating a separate target secret is optional.

```mermaid
flowchart TD
    A[Secret value updated] --> B["EventBridge rule\nPutSecretValue"]
    B --> C[Syncret]
    C --> D["Force ECS redeployment\nSYNCRET_AWS_ECS_FORCE_DEPLOY"]
    C --> E["Update target secret\n— optional —"]
```

---

## Prerequisites

When service redeployment is enabled, Syncret only triggers new deployments — it does not inject secrets into containers. Your ECS task definitions must already reference the secret so new tasks read the latest value at startup.

When both actions are enabled, Syncret always updates the target secret before requesting redeployment, so new tasks read the latest values. If the target update fails, no redeployment is requested.

---

## Next steps

- [Reference](reference.md) — all environment variables and the notification format
- [Deployment — AWS](deployment/aws.md) — step-by-step setup
- [How it works](how-it-works.md) — execution flow and design
