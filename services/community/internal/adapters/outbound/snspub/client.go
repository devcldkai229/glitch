// Package snspub publishes outbox envelopes to the domain-events SNS topic
// (event-backbone §2.5) for durable consumers (Notification, later Search).
//
// LOCAL_ONLY: the endpoint must be LocalStack. A real amazonaws.com endpoint
// is refused at construction, the same guard as s3store; publishing to real
// AWS needs its own approved change (GL-ADR-006).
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
	"github.com/devcldkai229/glitch/services/community/internal/relay"
)

// ErrInvalidConfig is returned for a missing topic or a non-LocalStack endpoint.
var ErrInvalidConfig = errors.New("snspub: invalid config")

// durableEvents are the Community event types with an SNS consumer
// (event-backbone §6): Notification sends SYSTEM notices for membership and
// ownership changes; Search will drop content of left/kicked members later.
var durableEvents = map[string]bool{
	"member.joined":                   true,
	"member.left":                     true,
	"member.kicked":                   true,
	"member.banned":                   true,
	"member.unbanned":                 true,
	"member.roles_changed":            true,
	"community.ownership_transferred": true,
	"community.archived":              true,
	"community.deleting":              true,
	// Search (GL-ADR-029): drop or (re)build AI chunks on consent changes and
	// purge a deleted channel from its indexes.
	"community.ai_settings_changed": true,
	"channel.deleted":               true,
	// Account erasure saga answer to Identity.
	"community.user_erasure_completed": true,
}

// Durable reports whether an event type is published to SNS.
func Durable(eventType string) bool { return durableEvents[eventType] }

// Config is LocalStack SNS.
type Config struct {
	Endpoint        string
	Region          string
	TopicARN        string
	AccessKeyID     string
	SecretAccessKey string
}

// Publisher sends one envelope per Publish call.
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
	api := sns.NewFromConfig(aws.Config{
		Region:      region,
		Credentials: credentials.NewStaticCredentialsProvider(ak, sk, ""),
	}, func(o *sns.Options) {
		o.BaseEndpoint = aws.String(cfg.Endpoint)
	})
	return &Publisher{api: api, topicARN: cfg.TopicARN}, nil
}

// PublishSNS publishes durable events; other event types are skipped (nil).
func (p *Publisher) PublishSNS(ctx context.Context, env relay.Envelope) error {
	if !Durable(env.EventType) {
		return nil
	}
	body, err := json.Marshal(env)
	if err != nil {
		return err
	}
	attrs := map[string]types.MessageAttributeValue{
		"event_type": {DataType: aws.String("String"), StringValue: aws.String(env.EventType)},
	}
	if env.CommunityID != "" {
		attrs["community_id"] = types.MessageAttributeValue{DataType: aws.String("String"), StringValue: aws.String(env.CommunityID)}
	}
	// CloudEvents binary mode + trace context of the relay's producer span
	// (GL-ADR-051, GL-ADR-061): consumers continue the trace from here.
	when, _ := time.Parse(time.RFC3339Nano, env.OccurredAt)
	for k, v := range events.Attributes(ctx, events.Meta{ID: env.EventID, Source: "/glitch/community", Type: events.Type(env.EventType), Time: when}) {
		attrs[k] = types.MessageAttributeValue{DataType: aws.String("String"), StringValue: aws.String(v)}
	}
	_, err = p.api.Publish(ctx, &sns.PublishInput{
		TopicArn:          aws.String(p.topicARN),
		Message:           aws.String(string(body)),
		MessageAttributes: attrs,
	})
	if err != nil {
		return fmt.Errorf("snspub: publish %s: %w", env.EventType, err)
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
	// Exact hosts only: a substring match would accept localstack.example.com.
	switch host {
	case "localhost", "127.0.0.1", "::1", "localstack", "glitch-localstack", "host.docker.internal":
		return nil
	}
	return fmt.Errorf("%w: endpoint host %q is not LocalStack", ErrInvalidConfig, host)
}
