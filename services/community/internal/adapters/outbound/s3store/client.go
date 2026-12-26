package s3store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/devcldkai229/glitch/libs/go/platform/s3conn"
)

// ErrUnavailable is returned when LocalStack/S3 cannot be reached.
var ErrUnavailable = errors.New("s3store: unavailable")

// ErrNotFound is returned when an object is missing.
var ErrNotFound = errors.New("s3store: object not found")

// ErrInvalidConfig is returned when S3 config is unsafe or incomplete.
var ErrInvalidConfig = errors.New("s3store: invalid config")

// Config for LocalStack-only object storage.
type Config struct {
	// Mode is localstack (default) or aws; see libs/go/platform/s3conn.
	Mode string
	// Profile is the shared-config profile used in aws mode.
	Profile string
	// Endpoint is used by the Go process (e.g. http://127.0.0.1:4566).
	Endpoint string
	// PresignEndpoint is embedded in URLs returned to the browser (e.g. http://localhost:4566).
	PresignEndpoint string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	PresignTTL      time.Duration
}

// Client talks to LocalStack S3 with path-style addressing.
type Client struct {
	api        *s3.Client
	presigner  *s3.PresignClient
	bucket     string
	presignTTL time.Duration
}

// New validates LocalStack-only endpoints and builds an S3 client.
func New(cfg Config) (*Client, error) {
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("%w: bucket required", ErrInvalidConfig)
	}
	conn, err := s3conn.New(context.Background(), s3conn.Config{
		Mode: cfg.Mode, Endpoint: cfg.Endpoint, PresignEndpoint: cfg.PresignEndpoint, Region: cfg.Region,
		AccessKeyID: cfg.AccessKeyID, SecretAccessKey: cfg.SecretAccessKey, Profile: cfg.Profile,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	ttl := cfg.PresignTTL
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &Client{api: conn.API, presigner: conn.Presign, bucket: cfg.Bucket, presignTTL: ttl}, nil
}

// PresignPut returns a short-lived PUT URL for the browser.
// When contentLength > 0 it is bound into the signed request so clients must
// send that exact Content-Length (LocalStack / AWS SigV4).
func (c *Client) PresignPut(ctx context.Context, objectKey, contentType string, contentLength int64) (string, error) {
	in := &s3.PutObjectInput{
		Bucket:      aws.String(c.bucket),
		Key:         aws.String(objectKey),
		ContentType: aws.String(contentType),
	}
	if contentLength > 0 {
		in.ContentLength = aws.Int64(contentLength)
	}
	out, err := c.presigner.PresignPutObject(ctx, in, s3.WithPresignExpires(c.presignTTL))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return out.URL, nil
}

// PresignGet returns a short-lived GET URL for avatar preview.
func (c *Client) PresignGet(ctx context.Context, objectKey string) (string, error) {
	out, err := c.presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(objectKey),
	}, s3.WithPresignExpires(c.presignTTL))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return out.URL, nil
}

// HeadObject returns content-type and size for an uploaded object.
func (c *Client) HeadObject(ctx context.Context, objectKey string) (string, int64, error) {
	out, err := c.api.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		if isNotFound(err) {
			return "", 0, ErrNotFound
		}
		return "", 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	ct := ""
	if out.ContentType != nil {
		ct = *out.ContentType
	}
	var size int64
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	return ct, size, nil
}

// GetObjectHeadBytes reads the first n bytes for magic-byte checks.
func (c *Client) GetObjectHeadBytes(ctx context.Context, objectKey string, n int) ([]byte, error) {
	if n <= 0 {
		n = 16
	}
	out, err := c.api.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(objectKey),
		Range:  aws.String(fmt.Sprintf("bytes=0-%d", n-1)),
	})
	if err != nil {
		if isNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer out.Body.Close()
	buf, err := io.ReadAll(io.LimitReader(out.Body, int64(n)))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return buf, nil
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") || strings.Contains(msg, "nosuchkey") || strings.Contains(msg, "404")
}

// GetObject streams a whole object (community icons/banners: a few MB at
// most). The caller closes the body.
func (c *Client) GetObject(ctx context.Context, objectKey string) (io.ReadCloser, string, int64, error) {
	out, err := c.api.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		if isNotFound(err) {
			return nil, "", 0, ErrNotFound
		}
		return nil, "", 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	ct := ""
	if out.ContentType != nil {
		ct = *out.ContentType
	}
	var size int64
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	return out.Body, ct, size, nil
}
