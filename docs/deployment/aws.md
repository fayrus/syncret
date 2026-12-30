# Deployment — AWS

Syncret runs as a Lambda container function triggered by EventBridge CloudTrail rules. Each use case requires its own function instance and event rule — one function per monitored secret.

---

## Prerequisites

- AWS CLI v2 configured with sufficient permissions
- Docker (with `buildx` only to build from source)
- An ECR repository for the Syncret image

---

## Supported events

| Event | `detail-type` | Action |
|---|---|---|
| `RotationSucceeded` | `AWS Service Event via CloudTrail` | Update the target secret, then redeploy ECS services (each if configured) |
| `PutSecretValue` | `AWS API Call via CloudTrail` | Update the target secret, then redeploy ECS services (each if configured) |
| `RotationFailed` | `AWS Service Event via CloudTrail` | Log a warning; no action |

Any other event fails with `event: unknown eventName`, so match only these event names in your EventBridge rules.

### Event shapes

**`RotationSucceeded`** — emitted by AWS as a Service Event. `requestParameters` is `null`; the secret ARN lives in `detail.additionalEventData.SecretId` (capital S).

**`PutSecretValue`** — emitted as an API Call via CloudTrail. The secret ARN is in `detail.requestParameters.secretId` (lowercase s).

Syncret resolves the ARN based on `eventName`, not `detail-type`, since `detail-type` differs between the two event shapes.

### Secret validation

After parsing, Syncret ignores any event that does not name the secret in `SYNCRET_AWS_SECRET_ARN` by its full ARN, its ARN without the 6-character suffix, or its name. An ignored event is logged as `event ignored: it refers to another secret`, sends no notification, and succeeds, so Lambda does not retry it. Filter each EventBridge rule by secret (Step 4) so these invocations do not happen at all.

---

## Step 1 — Create the IAM execution role

The Lambda function needs a role that allows it to read the source secret, optionally update the target secret, and optionally trigger ECS redeployments.

```bash
aws iam create-role \
  --role-name syncret-execution-role \
  --assume-role-policy-document '{
    "Version": "2012-10-17",
    "Statement": [{
      "Effect": "Allow",
      "Principal": { "Service": "lambda.amazonaws.com" },
      "Action": "sts:AssumeRole"
    }]
  }'

aws iam attach-role-policy \
  --role-name syncret-execution-role \
  --policy-arn arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole
```

Create `syncret-policy.json` with the minimum required permissions — remove sections that don't apply to your use case. Syncret reads the target secret before writing it, so the target needs both actions:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": ["secretsmanager:GetSecretValue"],
      "Resource": "arn:aws:secretsmanager:<region>:<account>:secret:<source-secret-name>-*"
    },
    {
      "Effect": "Allow",
      "Action": ["secretsmanager:GetSecretValue", "secretsmanager:PutSecretValue"],
      "Resource": "arn:aws:secretsmanager:<region>:<account>:secret:<target-secret-name>-*"
    },
    {
      "Effect": "Allow",
      "Action": ["ecs:UpdateService", "ecs:DescribeServices"],
      "Resource": "*"
    }
  ]
}
```

If a secret is encrypted with a customer managed KMS key instead of `aws/secretsmanager`, also allow `kms:Decrypt` on that key for each secret Syncret reads, and `kms:GenerateDataKey` for the target secret's key.

```bash
aws iam put-role-policy \
  --role-name syncret-execution-role \
  --policy-name syncret-policy \
  --policy-document file://syncret-policy.json
```

---

## Step 2 — Push the image to ECR

Lambda requires images to be stored in ECR — it cannot pull from Docker Hub or other public registries directly. The public Syncret image is multi-arch (`linux/amd64` and `linux/arm64`); Lambda requires a single-arch image, so you must specify the platform when pulling.

ARM64 (Graviton) is recommended for lower cost and better performance. The architecture you push must match the `--architectures` value in Step 3.

First, log in to ECR:

```bash
ECR=123456789012.dkr.ecr.us-east-1.amazonaws.com/syncret
VERSION=vX.Y.Z   # replace with a release tag from https://github.com/fayrus/syncret/releases

aws ecr get-login-password --region us-east-1 \
  | docker login --username AWS --password-stdin 123456789012.dkr.ecr.us-east-1.amazonaws.com
```

### Option A — Use the pre-built image from Docker Hub

```bash
docker pull --platform linux/arm64 fayrus/syncret:$VERSION   # or linux/amd64 for x86_64
docker tag fayrus/syncret:$VERSION $ECR:$VERSION
docker push $ECR:$VERSION
```

Pin a release tag (`vX.Y.Z`) rather than `latest`, so the image you run is the one you chose.

Release images are signed, except those up to `v0.6.3`. Lambda does not check signatures, so to confirm that the image was published by this repository's release workflow, verify it before you copy it; the commands are in [Verifying images](https://github.com/fayrus/syncret/security/policy) in the security policy.

### Option B — Build from source

From a checkout of the release tag:

```bash
docker buildx build \
  --platform linux/arm64 \
  --provenance=false \
  --build-arg VERSION=$VERSION \
  -t $ECR:$VERSION \
  --push .
```

Replace `linux/arm64` with `linux/amd64` to target x86_64.

---

## Step 3 — Create the Lambda function

Create one function per monitored secret. This example is the database rotation function; the [configuration examples](#configuration-examples) show the variables for both use cases. Save the environment as `syncret-rds-env.json`; the JSON form keeps comma-separated values such as `backend,worker` intact:

```json
{
  "Variables": {
    "SYNCRET_PROVIDER": "aws",
    "SYNCRET_AWS_SECRET_ARN": "arn:aws:secretsmanager:us-east-1:123456789012:secret:rds!db-00000000-0000-0000-0000-000000000000-AbCdEf",
    "SYNCRET_AWS_REGION": "us-east-1",
    "SYNCRET_AWS_TARGET_SECRET_ARN": "arn:aws:secretsmanager:us-east-1:123456789012:secret:my-app-secret-XyZaBc",
    "SYNCRET_TARGET_SECRET_KEYS": "password",
    "SYNCRET_AWS_ECS_FORCE_DEPLOY": "true",
    "SYNCRET_AWS_ECS_CLUSTER": "my-cluster",
    "SYNCRET_AWS_ECS_SERVICES": "backend,worker",
    "SYNCRET_INSTANCE_NAME": "Production",
    "SYNCRET_TIMEZONE": "America/Lima"
  }
}
```

```bash
aws lambda create-function \
  --function-name syncret-rds \
  --package-type Image \
  --code ImageUri=$ECR:$VERSION \
  --architectures arm64 \
  --role arn:aws:iam::123456789012:role/syncret-execution-role \
  --timeout 60 \
  --region us-east-1 \
  --environment file://syncret-rds-env.json
```

If the configuration is invalid, the function fails to initialize and CloudWatch Logs show `config: invalid` with the variable at fault.

To receive notifications, also set `SYNCRET_GCHAT_WEBHOOK` and/or `SYNCRET_SLACK_WEBHOOK` (see [Notifications](../reference.md#notifications)). Webhook URLs contain credentials; treat them like secrets. If the function runs in a VPC, it needs outbound internet access (for example, through a NAT gateway) to reach the webhooks.

---

## Step 4 — Create the EventBridge rule

Each use case uses a different CloudTrail event shape and requires its own rule and function. No CloudTrail trail is needed: Secrets Manager events reach EventBridge without one.

Filter each rule by the secret, as below. Without the filter, the rule invokes the function for every secret in the account; Syncret ignores those events (it logs `event ignored: it refers to another secret` and sends no notification), but each one still costs an invocation.

### Database rotation rule

Triggers on `RotationSucceeded`. `requestParameters` is null for this event; the secret is in `additionalEventData.SecretId`, always as the full ARN.

```bash
aws events put-rule \
  --name syncret-rds-rotation \
  --event-pattern '{
    "source": ["aws.secretsmanager"],
    "detail-type": ["AWS Service Event via CloudTrail"],
    "detail": {
      "eventSource": ["secretsmanager.amazonaws.com"],
      "eventName": ["RotationSucceeded"],
      "additionalEventData": {
        "SecretId": ["arn:aws:secretsmanager:us-east-1:123456789012:secret:my-db-credentials-AbCdEf"]
      }
    }
  }' \
  --region us-east-1

aws lambda add-permission \
  --function-name syncret-rds \
  --statement-id syncret-rds-eventbridge \
  --action lambda:InvokeFunction \
  --principal events.amazonaws.com \
  --source-arn arn:aws:events:us-east-1:123456789012:rule/syncret-rds-rotation

aws events put-targets \
  --rule syncret-rds-rotation \
  --targets 'Id=syncret-rds,Arn=arn:aws:lambda:us-east-1:123456789012:function:syncret-rds' \
  --region us-east-1
```

### App settings rule

Triggers on `PutSecretValue`. CloudTrail records `requestParameters.secretId` exactly as the caller sent it: the name, the ARN without its 6-character suffix, or the full ARN. List all three, so that writes are caught however the secret was named; a `prefix` filter would also match other secrets whose names start the same. It targets a second function, `syncret-app`, created as in Step 3 with the [app settings](#app-settings) variables.

```bash
aws events put-rule \
  --name syncret-app-settings \
  --event-pattern '{
    "source": ["aws.secretsmanager"],
    "detail-type": ["AWS API Call via CloudTrail"],
    "detail": {
      "eventSource": ["secretsmanager.amazonaws.com"],
      "eventName": ["PutSecretValue"],
      "requestParameters": {
        "secretId": [
          "my-app-settings",
          "arn:aws:secretsmanager:us-east-1:123456789012:secret:my-app-settings",
          "arn:aws:secretsmanager:us-east-1:123456789012:secret:my-app-settings-AbCdEf"
        ]
      }
    }
  }' \
  --region us-east-1

aws lambda add-permission \
  --function-name syncret-app \
  --statement-id syncret-app-eventbridge \
  --action lambda:InvokeFunction \
  --principal events.amazonaws.com \
  --source-arn arn:aws:events:us-east-1:123456789012:rule/syncret-app-settings

aws events put-targets \
  --rule syncret-app-settings \
  --targets 'Id=syncret-app,Arn=arn:aws:lambda:us-east-1:123456789012:function:syncret-app' \
  --region us-east-1
```

---

## ECS task definition

When service redeployment is enabled, Syncret only triggers new task launches — it does not inject secrets into containers. Your ECS task definition must already reference the secret the service reads (the target secret, or the source secret when no target is configured) so ECS fetches the latest value at container startup. The task execution role needs `secretsmanager:GetSecretValue` on that secret:

```json
{
  "containerDefinitions": [{
    "secrets": [{
      "name": "DB_PASSWORD",
      "valueFrom": "arn:aws:secretsmanager:us-east-1:123456789012:secret:my-app-secret-XyZaBc:password::"
    }]
  }]
}
```

---

## Configuration examples

### Database rotation

Copies the rotated database password into an application secret and restarts services.

```bash
SYNCRET_PROVIDER=aws
SYNCRET_AWS_SECRET_ARN=arn:aws:secretsmanager:us-east-1:123456789012:secret:rds!db-0a0aa000-0a00-0a00-aaa0-0aa0a000a00a-AbdosSu
SYNCRET_AWS_REGION=us-east-1
SYNCRET_AWS_TARGET_SECRET_ARN=arn:aws:secretsmanager:us-east-1:123456789012:secret:my-app-secret-XyZaBc
SYNCRET_TARGET_SECRET_KEYS=password
SYNCRET_AWS_ECS_FORCE_DEPLOY=true
SYNCRET_AWS_ECS_CLUSTER=my-cluster
SYNCRET_AWS_ECS_SERVICES=backend,worker
SYNCRET_INSTANCE_NAME="Production"
SYNCRET_TIMEZONE=America/Lima
SYNCRET_LOG_LEVEL=info
SYNCRET_LOG_FORMAT=json
```

### App settings

Restarts services when an application secret changes. No target secret update needed — the app reads the source secret directly.

```bash
SYNCRET_PROVIDER=aws
SYNCRET_AWS_SECRET_ARN=arn:aws:secretsmanager:us-east-1:123456789012:secret:my-app-settings-XyZaBc
SYNCRET_AWS_REGION=us-east-1
SYNCRET_AWS_ECS_FORCE_DEPLOY=true
SYNCRET_AWS_ECS_CLUSTER=my-cluster
SYNCRET_AWS_ECS_SERVICES=app
SYNCRET_LOG_LEVEL=info
SYNCRET_LOG_FORMAT=json
```

---

## Retries

EventBridge invokes Lambda asynchronously, and by default Lambda retries a failed invocation twice. Retries are safe: an unchanged target secret is not written again. Each attempt requests another ECS deployment and sends its own notification. To change the number of retries, or to send events that still fail to a queue or topic, use `aws lambda put-function-event-invoke-config`.

---

## Verify

Invoke the function with an empty event to check that it starts, reads its configuration, and reaches your webhooks. This run makes no AWS changes and is expected to fail with `event: unexpected source ""`:

```bash
aws lambda invoke \
  --function-name syncret-rds \
  --region us-east-1 \
  --cli-binary-format raw-in-base64-out \
  --payload '{}' \
  response.json && cat response.json
```

CloudWatch Logs show `handler execution failed` with that error, and each configured webhook receives a `❌ Failed` notification with `Event payload could not be parsed`. A `config: invalid` message instead means the configuration needs fixing.

To test the full flow, which changes the target secret and redeploys services, trigger a real event: `aws secretsmanager rotate-secret` for the database rotation function, or `aws secretsmanager put-secret-value` with the full secret ARN for the app settings function. CloudTrail events can take a few minutes to reach EventBridge.
