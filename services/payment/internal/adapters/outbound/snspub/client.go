// Package snspub publishes Payment events to the domain-events SNS topic
// (GL-ADR-058) for durable consumers (Notification tells the payer).
//
// LOCAL_ONLY: the endpoint must be LocalStack. A real amazonaws.com endpoint
// is refused at construction (GL-ADR-006).
package snspub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sns/types"

	"github.com/devcldkai229/glitch/libs/go/platform/events"
)

// ErrInvalidConfig is returned for a missing topic or a non-LocalStack endpoint.
var ErrInvalidConfig = errors.New("snspub: invalid config")

// Config is LocalStack SNS.
type Config struct {
	Endpoint, Region, TopicARN, AccessKeyID, SecretAccessKey string
}

// Publisher sends one message per event.
type Publisher struct {
	api      *sns.Client
	topicARN string
}

// New validates config and builds the client.
func New(cfg Config) (*Publisher, error) {
	if cfg.TopicARN == "" {
		return nil, fmt.Errorf("%w: topic ARN required", ErrInvalidConfig)
	}
	if err := ValidateLocalEndpoint(cfg.Endpoint); err != nil {
		return nil, err
	}
	region, ak, sk := cfg.Region, cfg.AccessKeyID, cfg.SecretAccessKey
	if region == "" {
		region = "ap-southeast-1"
	}
	if ak == "" {
		ak = "test"
	}
	if sk == "" {
		sk = "test"
	}
	api := sns.NewFromConfig(aws.Config{Region: region, Credentials: credentials.NewStaticCredentialsProvider(ak, sk, "")},
		func(o *sns.Options) { o.BaseEndpoint = aws.String(cfg.Endpoint) })
	return &Publisher{api: api, topicARN: cfg.TopicARN}, nil
}

// Event is one outbox row on the bus (the relay envelope of event-backbone
// §2.5: Notification decodes event_id, event_type, schema_version, payload).
type Event struct {
	ID         string
	Type       string
	Intent     string
	OccurredAt time.Time
	Payload    json.RawMessage
}

// Publish sends the envelope with event_type and CloudEvents binary-mode
// attributes carrying the trace (GL-ADR-051).
func (p *Publisher) Publish(ctx context.Context, e Event) error {
	body, err := json.Marshal(map[string]any{
		"event_id": e.ID, "event_type": e.Type, "schema_version": 1, "aggregate_type": "payment_intent",
		"aggregate_id": e.Intent, "occurred_at": e.OccurredAt.UTC().Format(time.RFC3339Nano), "payload": e.Payload,
	})
	if err != nil {
		return err
	}
	attrs := map[string]types.MessageAttributeValue{
		"event_type": {DataType: aws.String("String"), StringValue: aws.String(e.Type)},
	}
	for k, v := range events.Attributes(ctx, events.Meta{ID: e.ID, Source: "/glitch/payment", Type: events.Type(e.Type), Time: e.OccurredAt}) {
		attrs[k] = types.MessageAttributeValue{DataType: aws.String("String"), StringValue: aws.String(v)}
	}
	if _, err := p.api.Publish(ctx, &sns.PublishInput{TopicArn: aws.String(p.topicARN), Message: aws.String(string(body)), MessageAttributes: attrs}); err != nil {
		return fmt.Errorf("snspub: publish %s: %w", e.Type, err)
	}
	return nil
}

// ValidateLocalEndpoint accepts only LocalStack hosts.
func ValidateLocalEndpoint(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("%w: bad endpoint %q", ErrInvalidConfig, raw)
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, "amazonaws.com") {
		return fmt.Errorf("%w: refusing AWS public endpoint %q", ErrInvalidConfig, raw)
	}
	switch host {
	case "localhost", "127.0.0.1", "::1", "localstack", "glitch-localstack", "host.docker.internal":
		return nil
	}
	return fmt.Errorf("%w: endpoint host %q is not LocalStack", ErrInvalidConfig, host)
}
