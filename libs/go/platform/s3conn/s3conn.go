// Package s3conn builds the S3 API and presign clients every GLITCH service
// uses, in one of two explicit modes:
//
//   - localstack (default): the endpoint must be a local LocalStack host
//     (exact host allowlist), static dummy keys, path-style addressing. An AWS
//     endpoint is refused, so a mistyped .env can never reach real AWS.
//   - aws (S3_MODE=aws): real Amazon S3. Credentials come only from the AWS
//     shared config (a named profile or the default chain); static keys in the
//     service env are refused. The endpoint, when set, must be the regional
//     https://s3.<region>.amazonaws.com endpoint.
//
// Services keep their own s3store adapters; only client construction lives here.
package s3conn

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// Modes accepted in S3_MODE.
const (
	ModeLocalStack = "localstack"
	ModeAWS        = "aws"
)

const (
	defaultRegion = "ap-southeast-1"
	// credentialCheck bounds the startup credential lookup (profile or SSO cache).
	credentialCheck = 5 * time.Second
)

// ErrInvalidConfig is returned when the configuration is unsafe or incomplete.
var ErrInvalidConfig = errors.New("s3conn: invalid config")

// Config is the connection part of a service's S3 settings.
type Config struct {
	// Mode is "localstack" (default when empty) or "aws".
	Mode string
	// Endpoint is used by the Go process. LocalStack: http://127.0.0.1:4566.
	// AWS: empty or https://s3.<region>.amazonaws.com.
	Endpoint string
	// PresignEndpoint is embedded in browser URLs (LocalStack only; defaults to
	// Endpoint). In aws mode it must be empty or equal to Endpoint.
	PresignEndpoint string
	Region          string
	// AccessKeyID / SecretAccessKey: LocalStack dummy keys only. Refused in AWS mode.
	AccessKeyID     string
	SecretAccessKey string
	// Profile is the AWS shared-config profile (AWS mode). Empty uses the
	// default chain (AWS_PROFILE, env keys, SSO, instance role).
	Profile string
}

// Clients is what an s3store adapter needs.
type Clients struct {
	API     *s3.Client
	Presign *s3.PresignClient
	Mode    string
	Region  string
}

// Normalize returns the mode in canonical form, or an error for unknown values.
func Normalize(mode string) (string, error) {
	switch m := strings.ToLower(strings.TrimSpace(mode)); m {
	case "", ModeLocalStack:
		return ModeLocalStack, nil
	case ModeAWS:
		return ModeAWS, nil
	default:
		return "", fmt.Errorf("%w: S3_MODE %q (want localstack or aws)", ErrInvalidConfig, mode)
	}
}

// Enabled reports whether the settings ask for object storage at all: a bucket
// and either an endpoint (LocalStack) or AWS mode.
func Enabled(mode, endpoint, bucket string) bool {
	if strings.TrimSpace(bucket) == "" {
		return false
	}
	m, err := Normalize(mode)
	if err != nil {
		return true // let New report the bad mode instead of silently disabling
	}
	return m == ModeAWS || strings.TrimSpace(endpoint) != ""
}

// New validates cfg and builds the clients.
func New(ctx context.Context, cfg Config) (Clients, error) {
	mode, err := Normalize(cfg.Mode)
	if err != nil {
		return Clients{}, err
	}
	region := strings.TrimSpace(cfg.Region)
	if region == "" {
		region = defaultRegion
	}
	if mode == ModeAWS {
		return newAWS(ctx, cfg, region)
	}
	return newLocalStack(cfg, region)
}

func newLocalStack(cfg Config, region string) (Clients, error) {
	if err := ValidateLocalEndpoint(cfg.Endpoint); err != nil {
		return Clients{}, err
	}
	presignEndpoint := cfg.PresignEndpoint
	if presignEndpoint == "" {
		presignEndpoint = cfg.Endpoint
	}
	if err := ValidateLocalEndpoint(presignEndpoint); err != nil {
		return Clients{}, err
	}
	ak, sk := cfg.AccessKeyID, cfg.SecretAccessKey
	if ak == "" {
		ak = "test"
	}
	if sk == "" {
		sk = "test"
	}
	base := aws.Config{
		Region:      region,
		Credentials: credentials.NewStaticCredentialsProvider(ak, sk, ""),
		HTTPClient:  httpClient(),
	}
	api := s3.NewFromConfig(base, checksumsWhenRequired, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.Endpoint)
		o.UsePathStyle = true
	})
	// The presigner embeds the browser-reachable host; nothing rewrites a URL after signing.
	presignAPI := s3.NewFromConfig(base, checksumsWhenRequired, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(presignEndpoint)
		o.UsePathStyle = true
	})
	return Clients{API: api, Presign: s3.NewPresignClient(presignAPI), Mode: ModeLocalStack, Region: region}, nil
}

func newAWS(ctx context.Context, cfg Config, region string) (Clients, error) {
	if cfg.AccessKeyID != "" || cfg.SecretAccessKey != "" {
		return Clients{}, fmt.Errorf("%w: S3_MODE=aws takes credentials from the AWS profile; unset S3_ACCESS_KEY_ID/S3_SECRET_ACCESS_KEY", ErrInvalidConfig)
	}
	// Some services default PresignEndpoint to Endpoint; only a distinct value is a LocalStack leftover.
	if cfg.PresignEndpoint != "" && cfg.PresignEndpoint != cfg.Endpoint {
		return Clients{}, fmt.Errorf("%w: S3_PRESIGN_ENDPOINT is LocalStack-only; unset it with S3_MODE=aws", ErrInvalidConfig)
	}
	if err := ValidateAWSEndpoint(cfg.Endpoint, region); err != nil {
		return Clients{}, err
	}
	opts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(region),
		awsconfig.WithHTTPClient(httpClient()),
	}
	if p := strings.TrimSpace(cfg.Profile); p != "" {
		opts = append(opts, awsconfig.WithSharedConfigProfile(p))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return Clients{}, fmt.Errorf("%w: load AWS config: %v", ErrInvalidConfig, err)
	}
	// Fail at startup, not on the first upload, when the profile has no usable credentials.
	cctx, cancel := context.WithTimeout(ctx, credentialCheck)
	defer cancel()
	if _, err := awsCfg.Credentials.Retrieve(cctx); err != nil {
		return Clients{}, fmt.Errorf("%w: AWS credentials (profile %q): %v", ErrInvalidConfig, cfg.Profile, err)
	}
	api := s3.NewFromConfig(awsCfg, checksumsWhenRequired) // virtual-hosted style, regional endpoint
	return Clients{API: api, Presign: s3.NewPresignClient(api), Mode: ModeAWS, Region: region}, nil
}

// checksumsWhenRequired stops the SDK from adding flexible checksums by
// default. A presigned PUT would otherwise carry x-amz-checksum-crc32 of an
// empty body and real S3 rejects the browser's upload; ranged GETs (magic-byte
// sniffing) would log "no supported checksum" warnings.
func checksumsWhenRequired(o *s3.Options) {
	o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
}

// httpClient bounds connection setup and the wait for response headers; bodies
// (multi-MB video downloads) are not cut by a whole-request timeout.
func httpClient() *awshttp.BuildableClient {
	return awshttp.NewBuildableClient().
		WithDialerOptions(func(d *net.Dialer) { d.Timeout = 5 * time.Second }).
		WithTransportOptions(func(t *http.Transport) {
			t.TLSHandshakeTimeout = 5 * time.Second
			t.ResponseHeaderTimeout = 30 * time.Second
		})
}

// ValidateLocalEndpoint accepts only LocalStack hosts (exact match: a substring
// check would accept localstack.example.com).
func ValidateLocalEndpoint(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("%w: bad endpoint %q", ErrInvalidConfig, raw)
	}
	host := strings.ToLower(u.Hostname())
	if strings.HasSuffix(host, "amazonaws.com") {
		return fmt.Errorf("%w: refusing AWS endpoint %q in LocalStack mode (set S3_MODE=aws)", ErrInvalidConfig, raw)
	}
	switch host {
	case "localhost", "127.0.0.1", "::1", "localstack", "glitch-localstack", "host.docker.internal":
		return nil
	}
	return fmt.Errorf("%w: endpoint host %q is not LocalStack", ErrInvalidConfig, host)
}

// ValidateAWSEndpoint accepts an empty endpoint or exactly the regional S3 endpoint.
func ValidateAWSEndpoint(raw, region string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || (u.Path != "" && u.Path != "/") {
		return fmt.Errorf("%w: S3_ENDPOINT %q must be https://s3.%s.amazonaws.com", ErrInvalidConfig, raw, region)
	}
	if want := "s3." + region + ".amazonaws.com"; strings.ToLower(u.Host) != want {
		return fmt.Errorf("%w: S3_ENDPOINT host %q does not match region (want %s)", ErrInvalidConfig, u.Host, want)
	}
	return nil
}
