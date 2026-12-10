package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestR2StoreSaveAndPresign(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotCacheControl string
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotCacheControl = r.Header.Get("Cache-Control")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	store, err := NewR2Store(R2Config{
		AccountID:       "acct123",
		AccessKeyID:     "AKIAEXAMPLE",
		SecretAccessKey: "secret-key-example",
		Bucket:          "selvedge-media",
		PublicBaseURL:   "https://media.fpcc.example.com",
		Endpoint:        srv.URL,
	})
	if err != nil {
		t.Fatalf("NewR2Store failed: %v", err)
	}
	if store.Mode() != "cloudflare-r2" {
		t.Fatalf("Expected mode cloudflare-r2, got %s", store.Mode())
	}

	res, err := store.Save(context.Background(), "heritage polo front.webp", "image/webp", bytes.NewReader([]byte("RIFFxxxxWEBPVP8 ")), 16)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("Expected PUT, got %s", gotMethod)
	}
	if !strings.HasPrefix(gotPath, "/selvedge-media/media/") || !strings.HasSuffix(gotPath, "heritage_polo_front.webp") {
		t.Errorf("Unexpected R2 path: %s", gotPath)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=AKIAEXAMPLE/") {
		t.Errorf("Missing SigV4 Authorization header: %s", gotAuth)
	}
	if gotCacheControl != "public, max-age=31536000, immutable" {
		t.Errorf("Unexpected Cache-Control: %s", gotCacheControl)
	}
	if string(gotBody) != "RIFFxxxxWEBPVP8 " {
		t.Errorf("Uploaded body mismatch: %q", string(gotBody))
	}
	if !strings.HasPrefix(res.URL, "https://media.fpcc.example.com/media/") {
		t.Errorf("Unexpected public URL: %s", res.URL)
	}

	presign, err := store.PresignPut(context.Background(), "catalog/240/abc123.webp", "image/webp", 10*time.Minute)
	if err != nil {
		t.Fatalf("PresignPut failed: %v", err)
	}
	u, err := url.Parse(presign.UploadURL)
	if err != nil {
		t.Fatalf("Invalid presigned URL: %v", err)
	}
	q := u.Query()
	if q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" || q.Get("X-Amz-Signature") == "" {
		t.Errorf("Missing SigV4 query params in presigned URL: %s", presign.UploadURL)
	}
	if presign.PublicURL != "https://media.fpcc.example.com/catalog/240/abc123.webp" {
		t.Errorf("Unexpected presign PublicURL: %s", presign.PublicURL)
	}
}

func TestNewFromEnvPrefersR2WhenConfigured(t *testing.T) {
	t.Setenv("R2_ACCOUNT_ID", "acct123")
	t.Setenv("R2_ACCESS_KEY_ID", "ak123")
	t.Setenv("R2_SECRET_ACCESS_KEY", "sk123")
	t.Setenv("R2_BUCKET_NAME", "selvedge-media")
	t.Setenv("BLOB_READ_WRITE_TOKEN", "vercel_blob_rw_dummy")

	s := NewFromEnv(t.TempDir())
	if s.Mode() != "cloudflare-r2" {
		t.Fatalf("Expected NewFromEnv to prefer cloudflare-r2, got %s", s.Mode())
	}
}
