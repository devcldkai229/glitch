package s3store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/devcldkai229/glitch/services/messaging/internal/ports"
)

// Errors are the ports sentinels so use cases never import this adapter.
var (
	// ErrUnavailable is returned when LocalStack/S3 cannot be reached.
	ErrUnavailable = ports.ErrStorageUnavailable
	// ErrNotFound is returned when an object is missing.
	ErrNotFound = ports.ErrObjectMissing
	// ErrInvalidConfig is returned when S3 config is unsafe or incomplete.
	ErrInvalidConfig = errors.New("s3store: invalid config")
)

var _ ports.ObjectStore = (*Client)(nil)

// Config for LocalStack-only object storage.
type Config struct {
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
	if err := validateLocalEndpoint(cfg.Endpoint); err != nil {
		return nil, err
	}
	if err := validateLocalEndpoint(cfg.PresignEndpoint); err != nil {
		return nil, err
	}
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("%w: bucket required", ErrInvalidConfig)
	}
	region := cfg.Region
	if region == "" {
		region = "ap-southeast-1"
	}
	ak := cfg.AccessKeyID
	sk := cfg.SecretAccessKey
	if ak == "" {
		ak = "test"
	}
	if sk == "" {
		sk = "test"
	}
	ttl := cfg.PresignTTL
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}

	resolver := aws.EndpointResolverWithOptionsFunc(func(service, _ string, _ ...interface{}) (aws.Endpoint, error) {
		return aws.Endpoint{
			URL:               cfg.Endpoint,
			HostnameImmutable: true,
			SigningRegion:     region,
		}, nil
	})

	awsCfg := aws.Config{
		Region:                      region,
		Credentials:                 credentials.NewStaticCredentialsProvider(ak, sk, ""),
		EndpointResolverWithOptions: resolver,
	}

	api := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.UsePathStyle = true
	})

	// Presigner must embed the browser-reachable host without rewriting after sign.
	presignAPI := s3.NewFromConfig(aws.Config{
		Region:      region,
		Credentials: credentials.NewStaticCredentialsProvider(ak, sk, ""),
		EndpointResolverWithOptions: aws.EndpointResolverWithOptionsFunc(
			func(service, _ string, _ ...interface{}) (aws.Endpoint, error) {
				return aws.Endpoint{
					URL:               cfg.PresignEndpoint,
					HostnameImmutable: true,
					SigningRegion:     region,
				}, nil
			},
		),
	}, func(o *s3.Options) {
		o.UsePathStyle = true
	})

	return &Client{
		api:        api,
		presigner:  s3.NewPresignClient(presignAPI),
		bucket:     cfg.Bucket,
		presignTTL: ttl,
	}, nil
}

func validateLocalEndpoint(raw string) error {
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

// PresignGet returns a short-lived GET URL whose response headers are pinned by
// the signature: a fixed Content-Type (never what the uploader sent at PUT time)
// and Content-Disposition inline/attachment, so a download cannot be rendered as
// active content on the storage origin.
func (c *Client) PresignGet(ctx context.Context, objectKey, contentType, filename string, inline bool) (string, error) {
	disposition := "attachment"
	if inline {
		disposition = "inline"
	}
	out, err := c.presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket:                     aws.String(c.bucket),
		Key:                        aws.String(objectKey),
		ResponseContentType:        aws.String(contentType),
		ResponseContentDisposition: aws.String(disposition + `; filename*=UTF-8''` + url.PathEscape(filename)),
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

// GetObject streams a whole object (sticker files: a few hundred KB, immutable).
func (c *Client) GetObject(ctx context.Context, objectKey string) (io.ReadCloser, int64, error) {
	out, err := c.api.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(c.bucket), Key: aws.String(objectKey)})
	if err != nil {
		if isNotFound(err) {
			return nil, 0, ErrNotFound
		}
		return nil, 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	var size int64
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	return out.Body, size, nil
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") || strings.Contains(msg, "nosuchkey") || strings.Contains(msg, "404")
}

// DeleteObject removes an object (purge janitor). A missing object is success:
// S3 DeleteObject is idempotent and a retried purge must not fail forever.
func (c *Client) DeleteObject(ctx context.Context, objectKey string) error {
	_, err := c.api.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil && !isNotFound(err) {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}
