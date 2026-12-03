package s3conn

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{"": ModeLocalStack, "LocalStack": ModeLocalStack, " aws ": ModeAWS} {
		got, err := Normalize(in)
		if err != nil || got != want {
			t.Fatalf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := Normalize("minio"); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("unknown mode: %v", err)
	}
}

func TestEnabled(t *testing.T) {
	cases := []struct {
		mode, endpoint, bucket string
		want                   bool
	}{
		{"", "http://127.0.0.1:4566", "b", true},
		{"", "", "b", false},
		{"aws", "", "b", true},
		{"aws", "", "", false},
		{"bogus", "", "b", true},
	}
	for _, c := range cases {
		if got := Enabled(c.mode, c.endpoint, c.bucket); got != c.want {
			t.Errorf("Enabled(%q,%q,%q) = %v", c.mode, c.endpoint, c.bucket, got)
		}
	}
}

func TestLocalStackRefusesNonLocalHosts(t *testing.T) {
	for _, ep := range []string{
		"https://s3.ap-southeast-1.amazonaws.com",
		"http://localstack.example.com:4566",
		"http://10.0.0.5:4566",
		"not a url",
	} {
		if _, err := New(context.Background(), Config{Endpoint: ep}); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("endpoint %q accepted", ep)
		}
	}
}

func TestLocalStackPresignUsesBrowserHost(t *testing.T) {
	c, err := New(context.Background(), Config{Endpoint: "http://127.0.0.1:4566", PresignEndpoint: "http://localhost:4566"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != ModeLocalStack || c.Region != defaultRegion {
		t.Fatalf("mode/region = %s/%s", c.Mode, c.Region)
	}
	req, err := c.Presign.PresignGetObject(context.Background(), &s3.GetObjectInput{Bucket: aws.String("bkt"), Key: aws.String("a/b")},
		s3.WithPresignExpires(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(req.URL, "http://localhost:4566/bkt/a/b?") {
		t.Fatalf("presigned URL %q", req.URL)
	}
}

func TestAWSRefusesStaticKeysAndPresignEndpoint(t *testing.T) {
	if _, err := New(context.Background(), Config{Mode: "aws", AccessKeyID: "AKIA", SecretAccessKey: "x"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("static keys accepted: %v", err)
	}
	if _, err := New(context.Background(), Config{Mode: "aws", PresignEndpoint: "http://localhost:4566"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("presign endpoint accepted: %v", err)
	}
}

func TestValidateAWSEndpoint(t *testing.T) {
	ok := []string{"", "https://s3.ap-southeast-1.amazonaws.com", "https://s3.ap-southeast-1.amazonaws.com/"}
	for _, ep := range ok {
		if err := ValidateAWSEndpoint(ep, "ap-southeast-1"); err != nil {
			t.Errorf("%q: %v", ep, err)
		}
	}
	bad := []string{
		"http://s3.ap-southeast-1.amazonaws.com",
		"https://s3.us-east-1.amazonaws.com",
		"http://127.0.0.1:4566",
		"https://evil.example.com",
		"https://s3.ap-southeast-1.amazonaws.com/bucket",
	}
	for _, ep := range bad {
		if err := ValidateAWSEndpoint(ep, "ap-southeast-1"); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("%q accepted", ep)
		}
	}
}

// A presigned browser PUT must not carry an SDK checksum of an empty body:
// real S3 would reject the upload (LocalStack does not check).
func TestPresignedPutHasNoChecksum(t *testing.T) {
	t.Setenv("AWS_CONFIG_FILE", t.TempDir()+"/none")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", t.TempDir()+"/none")
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	for _, cfg := range []Config{
		{Mode: "aws", Region: "ap-southeast-1"},
		{Endpoint: "http://127.0.0.1:4566"},
	} {
		c, err := New(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		req, err := c.Presign.PresignPutObject(context.Background(), &s3.PutObjectInput{
			Bucket: aws.String("glitch-dev-public"), Key: aws.String("avatars/x"),
			ContentType: aws.String("image/png"), ContentLength: aws.Int64(10),
		}, s3.WithPresignExpires(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(req.URL), "checksum") {
			t.Fatalf("%s: presigned PUT carries a checksum: %s", c.Mode, req.URL)
		}
		if c.Mode == ModeAWS && !strings.HasPrefix(req.URL, "https://glitch-dev-public.s3.ap-southeast-1.amazonaws.com/avatars/x?") {
			t.Fatalf("aws URL %q", req.URL)
		}
	}
}

func TestAWSMissingProfileFailsFast(t *testing.T) {
	t.Setenv("AWS_CONFIG_FILE", t.TempDir()+"/none")
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", t.TempDir()+"/none")
	_, err := New(context.Background(), Config{Mode: "aws", Profile: "glitch-does-not-exist"})
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("missing profile: %v", err)
	}
}
