// Package s3store keeps Glint media in LocalStack S3 (GL-ADR-038): source
// uploads in the quarantine bucket (presigned PUT), renditions in the assets
// bucket (presigned GET, short TTL). LocalStack only: AWS endpoints are refused.
package s3store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

// ErrInvalidConfig: unsafe or incomplete configuration.
var ErrInvalidConfig = errors.New("s3store: invalid config")

// ErrNotFound: the object does not exist.
var ErrNotFound = errors.New("s3store: not found")

// Config for LocalStack-only object storage.
type Config struct {
	Endpoint         string
	Region           string
	QuarantineBucket string
	AssetsBucket     string
	AccessKeyID      string
	SecretAccessKey  string
	UploadTTL        time.Duration
}

// Client talks to LocalStack S3 with path-style addressing.
type Client struct {
	api        *s3.Client
	presign    *s3.PresignClient
	quarantine string
	assets     string
	uploadTTL  time.Duration
}

func validate(raw string) error {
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

// New validates the endpoint and builds the client.
func New(cfg Config) (*Client, error) {
	if err := validate(cfg.Endpoint); err != nil {
		return nil, err
	}
	if cfg.QuarantineBucket == "" || cfg.AssetsBucket == "" {
		return nil, fmt.Errorf("%w: both buckets required", ErrInvalidConfig)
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
	ttl := cfg.UploadTTL
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	api := s3.NewFromConfig(aws.Config{
		Region:      region,
		Credentials: credentials.NewStaticCredentialsProvider(ak, sk, ""),
		EndpointResolverWithOptions: aws.EndpointResolverWithOptionsFunc(func(string, string, ...interface{}) (aws.Endpoint, error) {
			return aws.Endpoint{URL: cfg.Endpoint, HostnameImmutable: true, SigningRegion: region}, nil
		}),
	}, func(o *s3.Options) { o.UsePathStyle = true })
	return &Client{api: api, presign: s3.NewPresignClient(api), quarantine: cfg.QuarantineBucket, assets: cfg.AssetsBucket, uploadTTL: ttl}, nil
}

// PresignUpload is a PUT into quarantine bound to content type and size.
func (c *Client) PresignUpload(ctx context.Context, key, contentType string, size int64) (string, error) {
	out, err := c.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(c.quarantine), Key: aws.String(key), ContentType: aws.String(contentType), ContentLength: aws.Int64(size),
	}, s3.WithPresignExpires(c.uploadTTL))
	if err != nil {
		return "", err
	}
	return out.URL, nil
}

func notFound(err error) bool {
	var ae smithy.APIError
	if errors.As(err, &ae) {
		switch ae.ErrorCode() {
		case "NotFound", "NoSuchKey", "404":
			return true
		}
	}
	return false
}

// HeadUpload returns the size of an uploaded quarantine object.
func (c *Client) HeadUpload(ctx context.Context, key string) (int64, error) {
	out, err := c.api.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(c.quarantine), Key: aws.String(key)})
	if err != nil {
		if notFound(err) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	return aws.ToInt64(out.ContentLength), nil
}

// PresignAsset is a short-lived GET of a rendition (inline).
func (c *Client) PresignAsset(ctx context.Context, key, contentType string, ttl time.Duration) (string, error) {
	out, err := c.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.assets), Key: aws.String(key), ResponseContentType: aws.String(contentType),
		ResponseContentDisposition: aws.String("inline"), ResponseCacheControl: aws.String("private, max-age=600"),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", err
	}
	return out.URL, nil
}

// DownloadUpload copies a quarantine object to a local file (transcoder),
// refusing more than max bytes.
func (c *Client) DownloadUpload(ctx context.Context, key, path string, max int64) (int64, error) {
	out, err := c.api.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(c.quarantine), Key: aws.String(key)})
	if err != nil {
		if notFound(err) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	defer out.Body.Close()
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(out.Body, max+1))
	if err != nil {
		return n, err
	}
	if n > max {
		return n, fmt.Errorf("s3store: object larger than %d bytes", max)
	}
	return n, nil
}

// UploadAsset stores a local file as a rendition object.
func (c *Client) UploadAsset(ctx context.Context, key, contentType, path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	_, err = c.api.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(c.assets), Key: aws.String(key), ContentType: aws.String(contentType),
		ContentLength: aws.Int64(st.Size()), Body: f, CacheControl: aws.String("private, max-age=31536000, immutable"),
	})
	return st.Size(), err
}
