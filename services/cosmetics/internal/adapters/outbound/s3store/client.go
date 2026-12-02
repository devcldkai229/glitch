// Package s3store keeps Designer Studio asset bytes in LocalStack S3
// (GL-ADR-035). LocalStack only: AWS public endpoints are refused, as in
// the other services' s3store packages.
package s3store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

// ErrUnavailable: LocalStack/S3 could not be reached.
var ErrUnavailable = errors.New("s3store: unavailable")

// ErrInvalidConfig: unsafe or incomplete configuration.
var ErrInvalidConfig = errors.New("s3store: invalid config")

// Config for LocalStack-only object storage.
type Config struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
}

// Client talks to LocalStack S3 with path-style addressing.
type Client struct {
	api    *s3.Client
	bucket string
}

// New validates the endpoint and builds the client.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("%w: bad endpoint", ErrInvalidConfig)
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, "amazonaws.com") {
		return nil, fmt.Errorf("%w: refusing AWS public endpoint", ErrInvalidConfig)
	}
	if host != "localhost" && host != "127.0.0.1" && host != "host.docker.internal" && !strings.Contains(host, "localstack") {
		return nil, fmt.Errorf("%w: endpoint host %q is not LocalStack", ErrInvalidConfig, host)
	}
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("%w: bucket required", ErrInvalidConfig)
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
	api := s3.NewFromConfig(aws.Config{
		Region:      region,
		Credentials: credentials.NewStaticCredentialsProvider(ak, sk, ""),
		EndpointResolverWithOptions: aws.EndpointResolverWithOptionsFunc(func(string, string, ...interface{}) (aws.Endpoint, error) {
			return aws.Endpoint{URL: cfg.Endpoint, HostnameImmutable: true, SigningRegion: region}, nil
		}),
	}, func(o *s3.Options) { o.UsePathStyle = true })
	return &Client{api: api, bucket: cfg.Bucket}, nil
}

// Put writes an object (asset sheets are content addressed and immutable).
func (c *Client) Put(ctx context.Context, key, contentType string, body []byte) error {
	_, err := c.api.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(c.bucket), Key: aws.String(key), ContentType: aws.String(contentType),
		ContentLength: aws.Int64(int64(len(body))), Body: bytes.NewReader(body),
		CacheControl: aws.String("public, max-age=31536000, immutable"),
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

// Get streams an object; ports.ErrNotFound when it is missing (for example
// after a LocalStack restart without persistence).
func (c *Client) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	out, err := c.api.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(c.bucket), Key: aws.String(key)})
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "nosuchkey") || strings.Contains(msg, "not found") || strings.Contains(msg, "404") {
			return nil, 0, ports.ErrNotFound
		}
		return nil, 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	var size int64
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	return out.Body, size, nil
}
