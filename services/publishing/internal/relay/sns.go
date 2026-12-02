package relay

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
var ErrInvalidConfig = errors.New("relay: invalid SNS config")

// SNSConfig is LocalStack SNS.
type SNSConfig struct {
	Endpoint, Region, TopicARN, AccessKeyID, SecretAccessKey string
}

// SNS publishes every Publishing event with an event_type attribute (the
// subscription filters of each queue pick what they consume).
//
// LOCAL_ONLY: a real amazonaws.com endpoint is refused; publishing to real AWS
// needs its own approved change (GL-ADR-006).
type SNS struct {
	api      *sns.Client
	topicARN string
}

// NewSNS validates config and builds the client.
func NewSNS(cfg SNSConfig) (*SNS, error) {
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
	}, func(o *sns.Options) { o.BaseEndpoint = aws.String(cfg.Endpoint) })
	return &SNS{api: api, topicARN: cfg.TopicARN}, nil
}

// Publish implements Publisher.
func (p *SNS) Publish(ctx context.Context, env Envelope) error {
	body, err := json.Marshal(env)
	if err != nil {
		return err
	}
	attrs := map[string]types.MessageAttributeValue{
		"event_type": {DataType: aws.String("String"), StringValue: aws.String(env.EventType)},
	}
	// CloudEvents binary mode + trace context (GL-ADR-051); the body is unchanged.
	when, _ := time.Parse(time.RFC3339Nano, env.OccurredAt)
	for k, v := range events.Attributes(ctx, events.Meta{ID: env.EventID, Source: "/glitch/publishing", Type: events.Type(env.EventType), Time: when}) {
		attrs[k] = types.MessageAttributeValue{DataType: aws.String("String"), StringValue: aws.String(v)}
	}
	if env.CommunityID != "" {
		attrs["community_id"] = types.MessageAttributeValue{DataType: aws.String("String"), StringValue: aws.String(env.CommunityID)}
	}
	if _, err := p.api.Publish(ctx, &sns.PublishInput{
		TopicArn: aws.String(p.topicARN), Message: aws.String(string(body)), MessageAttributes: attrs,
	}); err != nil {
		return fmt.Errorf("relay: sns publish %s: %w", env.EventType, err)
	}
	return nil
}

// ValidateLocalEndpoint accepts only LocalStack hosts (exact match).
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
