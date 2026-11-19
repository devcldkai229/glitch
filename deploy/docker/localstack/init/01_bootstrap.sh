#!/usr/bin/env bash
# Runs inside the LocalStack container when it is ready
# (mounted at /etc/localstack/init/ready.d/). LocalStack only: awslocal always
# targets this container, never real AWS.
#
# GLITCH_LOCAL_BOOTSTRAP=1 (Compose default) creates the same local SNS/SQS/S3
# resources as infra/terraform/live/local, with the same defaults, so a fresh
# `docker compose up` gives a working event bus without a manual apply.
# Set GLITCH_LOCAL_BOOTSTRAP=0 when you manage LocalStack with Terraform
# instead (GL-ADR-022 note). Every step is idempotent.
set -euo pipefail

if [[ "${GLITCH_LOCAL_BOOTSTRAP:-1}" != "1" ]]; then
  echo "[glitch-localstack] bootstrap off (GLITCH_LOCAL_BOOTSTRAP=${GLITCH_LOCAL_BOOTSTRAP:-})"
  exit 0
fi
command -v awslocal >/dev/null || { echo "[glitch-localstack] awslocal missing: not LocalStack, refusing" >&2; exit 1; }

REGION="${AWS_DEFAULT_REGION:-ap-southeast-1}"
ACCOUNT="000000000000"
TOPIC="glitch-local-domain-events"
QUEUES=(glitch-local-realtime glitch-local-search glitch-local-moderation glitch-local-notification)
BUCKETS=(glitch-local-uploads glitch-local-assets)
aws() { awslocal --region "$REGION" "$@"; }

TOPIC_ARN=$(aws sns create-topic --name "$TOPIC" --query TopicArn --output text)
echo "[glitch-localstack] topic $TOPIC_ARN"

# Events the notification consumer handles (filter on the event_type attribute).
NOTIFICATION_FILTER='{"event_type":["message.created","message.edited","message.deleted","member.kicked","member.banned","community.ownership_transferred"]}'

for q in "${QUEUES[@]}"; do
  dlq_url=$(aws sqs create-queue --queue-name "$q-dlq" --attributes MessageRetentionPeriod=1209600 --query QueueUrl --output text)
  dlq_arn="arn:aws:sqs:$REGION:$ACCOUNT:$q-dlq"
  url=$(aws sqs create-queue --queue-name "$q" --query QueueUrl --output text)
  # Same defaults as modules/messaging: visibility 30s, retention 4 days, redrive after 5.
  cat > /tmp/glitch-queue-attrs.json <<JSON
{"VisibilityTimeout":"30","MessageRetentionPeriod":"345600","RedrivePolicy":"{\"deadLetterTargetArn\":\"$dlq_arn\",\"maxReceiveCount\":\"5\"}"}
JSON
  aws sqs set-queue-attributes --queue-url "$url" --attributes file:///tmp/glitch-queue-attrs.json
  arn="arn:aws:sqs:$REGION:$ACCOUNT:$q"
  existing=$(aws sns list-subscriptions-by-topic --topic-arn "$TOPIC_ARN" --query "Subscriptions[?Endpoint=='$arn'].SubscriptionArn" --output text)
  if [[ -z "$existing" || "$existing" == "None" ]]; then
    sub=$(aws sns subscribe --topic-arn "$TOPIC_ARN" --protocol sqs --notification-endpoint "$arn" \
      --attributes RawMessageDelivery=true --query SubscriptionArn --output text)
  else
    sub="$existing"
  fi
  if [[ "$q" == "glitch-local-notification" ]]; then
    aws sns set-subscription-attributes --subscription-arn "$sub" --attribute-name FilterPolicy --attribute-value "$NOTIFICATION_FILTER"
  fi
  echo "[glitch-localstack] queue $q (dlq $dlq_url) subscribed"
done

CORS='{"CORSRules":[{"AllowedHeaders":["*"],"AllowedMethods":["GET","PUT","HEAD"],"AllowedOrigins":["http://localhost:3000","http://api.localhost","http://localhost"],"MaxAgeSeconds":3000}]}'
for b in "${BUCKETS[@]}"; do
  aws s3api head-bucket --bucket "$b" 2>/dev/null || aws s3api create-bucket --bucket "$b" --create-bucket-configuration LocationConstraint="$REGION" >/dev/null
  aws s3api put-public-access-block --bucket "$b" --public-access-block-configuration \
    BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true
  aws s3api put-bucket-cors --bucket "$b" --cors-configuration "$CORS"
  echo "[glitch-localstack] bucket $b"
done
echo "[glitch-localstack] bootstrap done"
