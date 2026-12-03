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
QUEUES=(glitch-local-realtime glitch-local-search glitch-local-moderation glitch-local-notification
        glitch-local-identity glitch-local-messaging glitch-local-community glitch-local-subscription
        glitch-local-community-discovery)
BUCKETS=(glitch-local-uploads glitch-local-assets)
aws() { awslocal --region "$REGION" "$@"; }

TOPIC_ARN=$(aws sns create-topic --name "$TOPIC" --query TopicArn --output text)
echo "[glitch-localstack] topic $TOPIC_ARN"

# Per-queue filter on the event_type attribute: each consumer receives only
# what it handles. Queues without an entry (realtime, search, moderation)
# receive every durable event.
declare -A FILTERS=(
  [glitch-local-notification]='{"event_type":["message.created","message.edited","message.deleted","message.author_purged","member.kicked","member.banned","member.joined","member.left","community.ownership_transferred","identity.user.deletion_started","identity.friend.requested","identity.friend.accepted","broadcast.started","payment.succeeded","payment.failed","payment.refunded","payment.refund_failed","voice_memory.report.ready","voice_memory.action_item.confirmed"]}'
  # Account erasure saga: Identity collects each service's answer.
  [glitch-local-identity]='{"event_type":["messaging.user_erasure_completed","community.user_erasure_completed","notification.user_erasure_completed","subscription.user_erasure_completed"]}'
  [glitch-local-messaging]='{"event_type":["identity.user.deletion_started"]}'
  [glitch-local-community]='{"event_type":["identity.user.deletion_started","entitlement.changed"]}'
  [glitch-local-subscription]='{"event_type":["identity.user.deletion_started"]}'
  # Home & Discover read models (GL-ADR-033): activity of public communities.
  # + trending Glints (GL-ADR-038 M3b): Publishing lifecycle and engagement.
  [glitch-local-community-discovery]='{"event_type":["message.created","message.deleted","message.author_purged","thread.created","thread.updated","member.joined","member.left","glint.published","glint.updated","glint.removed","glint.engagement"]}'
)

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
  if [[ -n "${FILTERS[$q]:-}" ]]; then
    aws sns set-subscription-attributes --subscription-arn "$sub" --attribute-name FilterPolicy --attribute-value "${FILTERS[$q]}"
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
