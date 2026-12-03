// Package s3store keeps Designer Studio asset bytes in S3 (GL-ADR-035):
// LocalStack by default, real S3 only with S3_MODE=aws (libs/go/platform/s3conn).
package s3store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/devcldkai229/glitch/libs/go/platform/s3conn"

	"github.com/devcldkai229/glitch/services/cosmetics/internal/ports"
)

// ErrUnavailable: LocalStack/S3 could not be reached.
var ErrUnavailable = errors.New("s3store: unavailable")

// ErrInvalidConfig: unsafe or incomplete configuration.
var ErrInvalidConfig = errors.New("s3store: invalid config")

// Config selects LocalStack (default) or real S3 (Mode "aws").
type Config struct {
	Mode            string
	Profile         string
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
}

// Client talks to the configured bucket.
type Client struct {
	api    *s3.Client
	bucket string
}

// New validates the endpoint for the mode and builds the client.
func New(cfg Config) (*Client, error) {
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("%w: bucket required", ErrInvalidConfig)
	}
	conn, err := s3conn.New(context.Background(), s3conn.Config{
		Mode: cfg.Mode, Endpoint: cfg.Endpoint, Region: cfg.Region,
		AccessKeyID: cfg.AccessKeyID, SecretAccessKey: cfg.SecretAccessKey, Profile: cfg.Profile,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	return &Client{api: conn.API, bucket: cfg.Bucket}, nil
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
