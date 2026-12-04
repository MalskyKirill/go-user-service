package storage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"go-microservice/models"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Exercise the real MinIO client's HTTP protocol without a running S3 server.
func testS3(t *testing.T, handle roundTripFunc) *S3Storage {
	t.Helper()
	client, err := minio.New("s3.example.test", &minio.Options{
		Creds:  credentials.NewStaticV4("access", "secret", ""),
		Secure: true, Region: "us-east-1", BucketLookup: minio.BucketLookupPath,
		Transport: handle,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &S3Storage{client: client, bucket: "audit-logs"}
}

func s3Response(r *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Request: r,
		Header: http.Header{"Content-Type": {"application/xml"}},
		Body:   io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)),
	}
}

func TestNewS3Storage(t *testing.T) {
	for _, secure := range []bool{false, true} {
		s, err := NewS3Storage("localhost:8333", "access", "secret", "audit-logs", secure)
		if err != nil {
			t.Fatal(err)
		}
		scheme := "http"
		if secure {
			scheme = "https"
		}
		if s.bucket != "audit-logs" || s.client.EndpointURL().String() != scheme+"://localhost:8333" {
			t.Fatalf("incorrect S3 configuration: bucket=%q endpoint=%s", s.bucket, s.client.EndpointURL())
		}
	}
	if _, err := NewS3Storage("http://localhost:8333/path", "access", "secret", "audit-logs", false); err == nil {
		t.Fatal("accepted an endpoint with a path")
	}
}

func TestS3EnsureBucket(t *testing.T) {
	for _, exists := range []bool{true, false} {
		t.Run(map[bool]string{true: "existing", false: "create"}[exists], func(t *testing.T) {
			var methods []string
			s := testS3(t, func(r *http.Request) (*http.Response, error) {
				methods = append(methods, r.Method)
				if r.URL.Path != "/audit-logs/" && r.URL.Path != "/audit-logs" {
					t.Errorf("unexpected bucket path: %s", r.URL.Path)
				}
				if r.Method == "HEAD" && !exists {
					return s3Response(r, 404, ""), nil
				}
				return s3Response(r, 200, ""), nil
			})
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if err := s.EnsureBucket(ctx); err != nil {
				t.Fatal(err)
			}
			want := []string{"HEAD"}
			if !exists {
				want = append(want, "PUT")
			}
			if !reflect.DeepEqual(methods, want) {
				t.Fatalf("S3 methods = %v; want %v", methods, want)
			}
		})
	}
}

func TestS3EnsureBucketRespectsDeadline(t *testing.T) {
	s := testS3(t, func(r *http.Request) (*http.Response, error) {
		return s3Response(r, 403, `<Error><Code>AccessDenied</Code><Message>denied</Message></Error>`), nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := s.EnsureBucket(ctx); !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "audit-logs") {
		t.Fatalf("EnsureBucket() error = %v; want wrapped deadline and bucket name", err)
	}
}

func TestS3WriteAuditJSONAndUniqueKeys(t *testing.T) {
	event := models.AuditEvent{
		Action: "CREATE", UserID: 42, Status: "success",
		Timestamp: time.Date(2026, 12, 4, 17, 0, 0, 123, time.FixedZone("MSK", 3*60*60)),
	}
	keys := make(map[string]bool)
	keyPattern := regexp.MustCompile(`^/audit-logs/CREATE/20261204T140000\.000000123Z-42-[0-9a-f]{32}\.json$`)
	s := testS3(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != "PUT" || !keyPattern.MatchString(r.URL.Path) {
			t.Errorf("unexpected audit request: %s %s", r.Method, r.URL)
		}
		if keys[r.URL.Path] {
			t.Errorf("audit key collision: %s", r.URL.Path)
		}
		keys[r.URL.Path] = true
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q; want application/json", got)
		}
		var got models.AuditEvent
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("invalid audit JSON: %v", err)
		}
		if got.Action != event.Action || got.UserID != event.UserID || got.Status != event.Status || !got.Timestamp.Equal(event.Timestamp) {
			t.Errorf("stored event = %+v; want %+v", got, event)
		}
		return s3Response(r, 200, ""), nil
	})
	for range 2 {
		if err := s.WriteAudit(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}
	if len(keys) != 2 {
		t.Fatalf("stored %d objects; want 2 distinct objects", len(keys))
	}
}

func TestS3WriteAuditPropagatesError(t *testing.T) {
	s := testS3(t, func(r *http.Request) (*http.Response, error) {
		return s3Response(r, 403, `<Error><Code>AccessDenied</Code><Message>denied</Message></Error>`), nil
	})
	err := s.WriteAudit(context.Background(), models.AuditEvent{Action: "DELETE", UserID: 1, Timestamp: time.Now()})
	if got := minio.ToErrorResponse(err); got.Code != "AccessDenied" {
		t.Fatalf("WriteAudit() error = %v; want AccessDenied", err)
	}
}
