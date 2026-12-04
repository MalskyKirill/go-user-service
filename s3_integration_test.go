package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-microservice/config"
	"go-microservice/models"
	"go-microservice/services"
	"go-microservice/storage"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Opt in explicitly; ordinary unit tests need neither Docker nor network access.
func TestS3Integration(t *testing.T) {
	endpoint := os.Getenv("S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("set S3_TEST_ENDPOINT to run against a real S3-compatible server")
	}
	access, secret := "auditadmin", "auditsecret123"
	if value, ok := os.LookupEnv("S3_TEST_ACCESS_KEY"); ok {
		access = value
	}
	if value, ok := os.LookupEnv("S3_TEST_SECRET_KEY"); ok {
		secret = value
	}
	secure := false
	if value, ok := os.LookupEnv("S3_TEST_SECURE"); ok {
		var err error
		secure, err = strconv.ParseBool(value)
		if err != nil {
			t.Fatalf("invalid S3_TEST_SECURE: %v", err)
		}
	}
	bucket := "audit-test-" + strings.ToLower(rand.Text())
	s3, err := storage.NewS3Storage(endpoint, access, secret, bucket, secure)
	if err != nil {
		t.Fatal(err)
	}
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(access, secret, ""),
		Secure: secure, Region: "us-east-1", BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s3.EnsureBucket(ctx); err != nil {
		t.Fatal(err)
	}
	// Remove only the uniquely named bucket owned by this test.
	t.Cleanup(func() {
		cleanup, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		for object := range client.ListObjects(cleanup, bucket, minio.ListObjectsOptions{Recursive: true}) {
			if object.Err != nil {
				t.Errorf("list during cleanup: %v", object.Err)
				break
			}
			if err := client.RemoveObject(cleanup, bucket, object.Key, minio.RemoveObjectOptions{}); err != nil {
				t.Errorf("remove test object: %v", err)
			}
		}
		if err := client.RemoveBucket(cleanup, bucket); err != nil {
			t.Errorf("remove test bucket: %v", err)
		}
	})
	audit := services.NewAuditService(s3)
	var once sync.Once
	drain := func() { once.Do(audit.Close) }
	t.Cleanup(drain)
	h := newHTTPHandler(config.Config{RateLimit: 1000000, RateBurst: 100},
		services.NewUserService(storage.NewUserStorage(), audit))
	for _, tt := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/api/users", `{"name":"Alice","email":"alice@example.com"}`, 201},
		{"PUT", "/api/users/1", `{"name":"Bob","email":"bob@example.com"}`, 200},
		{"DELETE", "/api/users/1", "", 204},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body)))
		if w.Code != tt.status {
			t.Fatalf("%s %s: %d %s", tt.method, tt.path, w.Code, w.Body)
		}
	}
	drain()
	seen := make(map[string]int)
	for object := range client.ListObjects(ctx, bucket, minio.ListObjectsOptions{Recursive: true}) {
		if object.Err != nil {
			t.Fatal(object.Err)
		}
		reader, err := client.GetObject(ctx, bucket, object.Key, minio.GetObjectOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var event models.AuditEvent
		err = json.NewDecoder(reader).Decode(&event)
		_ = reader.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", object.Key, err)
		}
		if event.UserID != 1 || event.Status != "success" || event.Timestamp.IsZero() || !strings.HasPrefix(object.Key, event.Action+"/") {
			t.Errorf("invalid audit object %s: %+v", object.Key, event)
		}
		seen[event.Action]++
	}
	if len(seen) != 3 || seen["CREATE"] != 1 || seen["UPDATE"] != 1 || seen["DELETE"] != 1 {
		t.Fatalf("S3 audit events = %v; want exactly one event per mutation", seen)
	}
}
