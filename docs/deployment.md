# Deployment

Syncret runs on AWS: a Lambda container function, triggered by EventBridge rules that match Secrets Manager events recorded by CloudTrail.

→ [Deployment — AWS](deployment/aws.md) covers the IAM role, the image copy to ECR, the function, and the EventBridge rules.
