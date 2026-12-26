// Package sqsconsumer long-polls the notification queue (SNS raw delivery of
// relay envelopes) and hands each body to a handler. A message is deleted
// only after the handler succeeded; any error leaves it for redelivery after
// the visibility timeout and, past maxReceiveCount, the DLQ (F-005/F-006).
//
// LOCAL_ONLY: the endpoint and queue URL must be LocalStack, the same guard
// as the SNS publishers; consuming real AWS needs its own approved change.
package sqsconsumer

import (
	"context"
	"errors"
	"fmt"
	"github.com/devcldkai229/glitch/libs/go/platform/events"
	"go.opentelemetry.io/otel/trace"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/devcldkai229/glitch/libs/go/platform/obs"
)

// ErrInvalidConfig is a missing queue or a non-LocalStack endpoint.
var ErrInvalidConfig = errors.New("sqsconsumer: invalid config")

// Config is LocalStack SQS.
type Config struct {
	Endpoint        string
	Region          string
	QueueURL        string
	AccessKeyID     string
	SecretAccessKey string
	// WaitSeconds is the long-poll time (≤ 20).
	WaitSeconds int32
}

// ValidateLocalEndpoint accepts only LocalStack hosts (exact match).
func ValidateLocalEndpoint(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("%w: bad endpoint", ErrInvalidConfig)
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, "amazonaws.com") {
		return fmt.Errorf("%w: refusing AWS public endpoint", ErrInvalidConfig)
	}
	switch host {
	case "localhost", "127.0.0.1", "::1", "localstack", "glitch-localstack", "host.docker.internal":
		return nil
	}
	return fmt.Errorf("%w: endpoint host %q is not LocalStack", ErrInvalidConfig, host)
}

// Handler processes one message body; a nil error deletes the message.
type Handler func(ctx context.Context, body []byte) error

// Consumer is the receive loop.
type Consumer struct {
	api      *sqs.Client
	queueURL string
	wait     int32
}

// New validates config and builds the client.
func New(cfg Config) (*Consumer, error) {
	if cfg.QueueURL == "" {
		return nil, fmt.Errorf("%w: queue URL required", ErrInvalidConfig)
	}
	if err := ValidateLocalEndpoint(cfg.Endpoint); err != nil {
		return nil, err
	}
	if err := ValidateLocalEndpoint(cfg.QueueURL); err != nil {
		return nil, err
	}
	region := cfg.Region
	if region == "" {
		region = "ap-southeast-1"
	}
	ak, sk := cfg.AccessKeyID, cfg.SecretAccessKey
	if ak == "" {
		ak = "test"
	}
	if sk == "" {
		sk = "test"
	}
	wait := cfg.WaitSeconds
	if wait <= 0 || wait > 20 {
		wait = 20
	}
	api := sqs.NewFromConfig(aws.Config{
		Region:      region,
		Credentials: credentials.NewStaticCredentialsProvider(ak, sk, ""),
	}, func(o *sqs.Options) { o.BaseEndpoint = aws.String(cfg.Endpoint) })
	return &Consumer{api: api, queueURL: cfg.QueueURL, wait: wait}, nil
}

// Run receives until ctx is done. Messages of one batch run in order; the
// handler bounds its own outbound calls with timeouts.
func (c *Consumer) Run(ctx context.Context, handle Handler, perMessage time.Duration) error {
	backoff := time.Second
	for ctx.Err() == nil {
		out, err := c.api.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl: aws.String(c.queueURL), MaxNumberOfMessages: 10, WaitTimeSeconds: c.wait,
			// CloudEvents ce_* attributes and the W3C trace context (GL-ADR-051).
			MessageAttributeNames: []string{"All"},
		})
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			obs.Logf(ctx, "sqs: receive: %v (retry in %s)", err, backoff)
			select {
			case <-ctx.Done():
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		backoff = time.Second
		for _, m := range out.Messages {
			if m.Body == nil || m.ReceiptHandle == nil {
				continue
			}
			attrs := map[string]string{}
			for k, v := range m.MessageAttributes {
				if v.StringValue != nil {
					attrs[k] = *v.StringValue
				}
			}
			kind := attrs["event_type"]
			if kind == "" {
				kind = attrs["ce_type"]
			}
			// The handling span joins the producer's trace when the message carries one.
			mctx, span := events.Start(events.Extract(ctx, attrs), trace.SpanKindConsumer, "consume", kind)
			mctx, cancel := context.WithTimeout(mctx, perMessage)
			err := handle(mctx, []byte(*m.Body))
			cancel()
			if err != nil {
				span.RecordError(err)
			}
			span.End()
			if err != nil {
				// Left in the queue: redelivered, then DLQ. Never log the body.
				obs.Logf(ctx, "sqs: message %s not processed: %v", aws.ToString(m.MessageId), err)
				continue
			}
			if _, err := c.api.DeleteMessage(ctx, &sqs.DeleteMessageInput{
				QueueUrl: aws.String(c.queueURL), ReceiptHandle: m.ReceiptHandle,
			}); err != nil {
				obs.Logf(ctx, "sqs: delete %s: %v (will be redelivered; handler is idempotent)", aws.ToString(m.MessageId), err)
			}
		}
	}
	return ctx.Err()
}
