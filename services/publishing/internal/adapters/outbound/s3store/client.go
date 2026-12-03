// Package s3store keeps Glint media in S3 (GL-ADR-038): source
// uploads in the quarantine bucket (presigned PUT), renditions in the assets
// bucket (presigned GET, short TTL). LocalStack by default; real S3 only with
// S3_MODE=aws (libs/go/platform/s3conn).
package s3store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"github.com/devcldkai229/glitch/libs/go/platform/s3conn"
)

// ErrInvalidConfig: unsafe or incomplete configuration.
var ErrInvalidConfig = errors.New("s3store: invalid config")

// ErrNotFound: the object does not exist.
var ErrNotFound = errors.New("s3store: not found")

// Config selects LocalStack (default) or real S3 (Mode "aws").
type Config struct {
	Mode             string
	Profile          string
	Endpoint         string
	Region           string
	QuarantineBucket string
	AssetsBucket     string
	AccessKeyID      string
	SecretAccessKey  string
	UploadTTL        time.Duration
}

// Client talks to the quarantine and assets buckets.
type Client struct {
	api        *s3.Client
	presign    *s3.PresignClient
	quarantine string
	assets     string
	uploadTTL  time.Duration
}

// New validates the endpoint for the mode and builds the client.
func New(cfg Config) (*Client, error) {
	if cfg.QuarantineBucket == "" || cfg.AssetsBucket == "" {
		return nil, fmt.Errorf("%w: both buckets required", ErrInvalidConfig)
	}
	conn, err := s3conn.New(context.Background(), s3conn.Config{
		Mode: cfg.Mode, Endpoint: cfg.Endpoint, Region: cfg.Region,
		AccessKeyID: cfg.AccessKeyID, SecretAccessKey: cfg.SecretAccessKey, Profile: cfg.Profile,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	ttl := cfg.UploadTTL
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &Client{api: conn.API, presign: conn.Presign, quarantine: cfg.QuarantineBucket, assets: cfg.AssetsBucket, uploadTTL: ttl}, nil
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
