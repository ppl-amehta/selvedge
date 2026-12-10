package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

const (
	// DefaultR2MaxUploadBytes caps direct server-proxied R2 uploads at 16 MiB (4 MB on serverless).
	DefaultR2MaxUploadBytes int64 = 16 << 20
	r2Region                      = "auto"
	r2Service                     = "s3"
)

// PresignResult provides a direct-to-object-store PUT URL so edge devices bypass serverless body caps.
type PresignResult struct {
	UploadURL   string            `json:"uploadUrl"`
	PublicURL   string            `json:"publicUrl"`
	ObjectKey   string            `json:"objectKey"`
	Method      string            `json:"method"`
	Headers     map[string]string `json:"headers"`
	ExpiresAt   int64             `json:"expiresAt"`
	StorageMode string            `json:"storage"`
}

// PresigningStore is optionally implemented by object stores that support direct browser/edge uploads.
type PresigningStore interface {
	PresignPut(ctx context.Context, objectKey string, contentType string, ttl time.Duration) (*PresignResult, error)
}

// R2Config configures Cloudflare R2 (S3-compatible API with $0 egress).
type R2Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	PublicBaseURL   string
	Endpoint        string // Optional override for unit tests
	Prefix          string
}

// R2Store persists media directly to Cloudflare R2 using AWS Signature V4.
type R2Store struct {
	cfg      R2Config
	endpoint string
	maxBytes int64
	client   *http.Client
}

// NewR2Store constructs an R2Store from explicit config.
func NewR2Store(cfg R2Config) (*R2Store, error) {
	cfg.AccountID = strings.TrimSpace(cfg.AccountID)
	cfg.AccessKeyID = strings.TrimSpace(cfg.AccessKeyID)
	cfg.SecretAccessKey = strings.TrimSpace(cfg.SecretAccessKey)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.PublicBaseURL = strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURL), "/")
	cfg.Prefix = strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	if cfg.Prefix == "" {
		cfg.Prefix = "media"
	}

	if cfg.Endpoint == "" {
		if cfg.AccountID == "" {
			return nil, errors.New("R2_ACCOUNT_ID is required")
		}
		cfg.Endpoint = fmt.Sprintf("https://%s.r2.cloudflarestorage.com", cfg.AccountID)
	}
	cfg.Endpoint = strings.TrimRight(cfg.Endpoint, "/")

	if cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" || cfg.Bucket == "" {
		return nil, errors.New("R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY, and R2_BUCKET_NAME are required")
	}

	maxBytes := DefaultR2MaxUploadBytes
	if isServerlessEnv() {
		maxBytes = DefaultVercelMaxUploadBytes
	}

	return &R2Store{
		cfg:      cfg,
		endpoint: cfg.Endpoint,
		maxBytes: maxBytes,
		client:   &http.Client{Timeout: 30 * time.Second},
	}, nil
}

// NewR2FromEnv constructs an R2Store if all required R2_* environment variables are present.
func NewR2FromEnv() (*R2Store, bool) {
	acct := strings.TrimSpace(os.Getenv("R2_ACCOUNT_ID"))
	ak := strings.TrimSpace(os.Getenv("R2_ACCESS_KEY_ID"))
	sk := strings.TrimSpace(os.Getenv("R2_SECRET_ACCESS_KEY"))
	bucket := strings.TrimSpace(os.Getenv("R2_BUCKET_NAME"))
	if acct == "" || ak == "" || sk == "" || bucket == "" {
		return nil, false
	}
	store, err := NewR2Store(R2Config{
		AccountID:       acct,
		AccessKeyID:     ak,
		SecretAccessKey: sk,
		Bucket:          bucket,
		PublicBaseURL:   os.Getenv("R2_PUBLIC_BASE_URL"),
	})
	if err != nil {
		return nil, false
	}
	return store, true
}

func (s *R2Store) Mode() string     { return "cloudflare-r2" }
func (s *R2Store) IsRemote() bool   { return true }
func (s *R2Store) MaxBytes() int64  { return s.maxBytes }
func (s *R2Store) LocalDir() string { return "" }

func (s *R2Store) publicURL(objectKey string) string {
	key := strings.TrimLeft(objectKey, "/")
	if s.cfg.PublicBaseURL != "" {
		return fmt.Sprintf("%s/%s", s.cfg.PublicBaseURL, key)
	}
	return fmt.Sprintf("%s/%s/%s", s.endpoint, s.cfg.Bucket, key)
}

// Save uploads a server-proxied file directly to R2 with immutable CDN caching headers.
func (s *R2Store) Save(ctx context.Context, originalFilename string, contentType string, r io.Reader, declaredSize int64) (*UploadResult, error) {
	if declaredSize > s.maxBytes {
		return nil, fmt.Errorf("%w (%d MB max)", ErrFileTooLarge, s.maxBytes/(1<<20))
	}
	payload, err := readLimited(r, s.maxBytes)
	if err != nil {
		return nil, err
	}

	cleanFilename := sanitizeFilename(originalFilename)
	detectedType := detectContentType(cleanFilename, contentType, payload)
	objectKey := fmt.Sprintf("%s/%s", s.cfg.Prefix, cleanFilename)
	targetURL := fmt.Sprintf("%s/%s/%s", s.endpoint, s.cfg.Bucket, objectKey)

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("failed to create r2 request: %w", err)
	}

	payloadHash := sha256Hex(payload)
	now := time.Now().UTC()
	req.Header.Set("Content-Type", detectedType)
	req.Header.Set("Cache-Control", "public, max-age=31536000, immutable")
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("x-amz-date", now.Format("20060102T150405Z"))
	req.ContentLength = int64(len(payload))

	s.signRequest(req, payloadHash, now)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("r2 upload request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return nil, fmt.Errorf("r2 upload rejected (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return &UploadResult{
		URL:         s.publicURL(objectKey),
		Filename:    cleanFilename,
		Size:        int64(len(payload)),
		ContentType: detectedType,
		StorageMode: s.Mode(),
	}, nil
}

// PresignPut issues a short-lived SigV4 presigned PUT URL for direct edge/browser uploads.
func (s *R2Store) PresignPut(_ context.Context, objectKey string, contentType string, ttl time.Duration) (*PresignResult, error) {
	cleanKey := strings.TrimLeft(strings.TrimSpace(objectKey), "/")
	if cleanKey == "" {
		return nil, errors.New("objectKey is required")
	}
	if ttl <= 0 || ttl > 3600*time.Second {
		ttl = 15 * time.Minute
	}
	if strings.TrimSpace(contentType) == "" {
		contentType = "image/webp"
	}

	now := time.Now().UTC()
	dateStamp := now.Format("20060102")
	amzDate := now.Format("20060102T150405Z")
	scope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, r2Region, r2Service)

	parsedEndpoint, err := url.Parse(s.endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid r2 endpoint: %w", err)
	}
	host := parsedEndpoint.Host
	canonicalURI := fmt.Sprintf("/%s/%s", s.cfg.Bucket, encodeS3Path(cleanKey))

	queryParams := url.Values{}
	queryParams.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	queryParams.Set("X-Amz-Credential", fmt.Sprintf("%s/%s", s.cfg.AccessKeyID, scope))
	queryParams.Set("X-Amz-Date", amzDate)
	queryParams.Set("X-Amz-Expires", fmt.Sprintf("%d", int(ttl.Seconds())))
	queryParams.Set("X-Amz-SignedHeaders", "host")

	canonicalQuery := encodeCanonicalQuery(queryParams)
	canonicalHeaders := fmt.Sprintf("host:%s\n", host)
	canonicalRequest := strings.Join([]string{
		http.MethodPut,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders,
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	sigKey := deriveSigningKey(s.cfg.SecretAccessKey, dateStamp, r2Region, r2Service)
	signature := hex.EncodeToString(hmacSHA256(sigKey, stringToSign))

	uploadURL := fmt.Sprintf("%s%s?%s&X-Amz-Signature=%s", s.endpoint, canonicalURI, canonicalQuery, signature)

	return &PresignResult{
		UploadURL: uploadURL,
		PublicURL: s.publicURL(cleanKey),
		ObjectKey: cleanKey,
		Method:    http.MethodPut,
		Headers: map[string]string{
			"Content-Type":  contentType,
			"Cache-Control": "public, max-age=31536000, immutable",
		},
		ExpiresAt:   now.Add(ttl).UnixMilli(),
		StorageMode: s.Mode(),
	}, nil
}

func (s *R2Store) signRequest(req *http.Request, payloadHash string, now time.Time) {
	dateStamp := now.Format("20060102")
	amzDate := now.Format("20060102T150405Z")
	scope := fmt.Sprintf("%s/%s/%s/aws4_request", dateStamp, r2Region, r2Service)

	host := req.URL.Host
	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalRequest := strings.Join([]string{
		req.Method,
		encodeS3Path(req.URL.Path),
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	sigKey := deriveSigningKey(s.cfg.SecretAccessKey, dateStamp, r2Region, r2Service)
	signature := hex.EncodeToString(hmacSHA256(sigKey, stringToSign))
	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.cfg.AccessKeyID, scope, signedHeaders, signature,
	))
}

func encodeS3Path(p string) string {
	parts := strings.Split(p, "/")
	for i, seg := range parts {
		parts[i] = strings.ReplaceAll(url.PathEscape(seg), "+", "%20")
	}
	return strings.Join(parts, "/")
}

func encodeCanonicalQuery(v url.Values) string {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		escK := awsQueryEscape(k)
		vals := v[k]
		sort.Strings(vals)
		for _, val := range vals {
			parts = append(parts, escK+"="+awsQueryEscape(val))
		}
	}
	return strings.Join(parts, "&")
}

func awsQueryEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func deriveSigningKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
