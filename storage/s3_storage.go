package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"go-microservice/models"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type S3Storage struct {
	client *minio.Client
	bucket string
}

func NewS3Storage(
	endpoint, accessKey, secretKey, bucket string,
	secure bool,
) (*S3Storage, error) {

	client, err := minio.New(endpoint, &minio.Options{
		Creds: credentials.NewStaticV4(
			accessKey,
			secretKey,
			"",
		),
		Secure:       secure,
		Region:       "us-east-1",
		BucketLookup: minio.BucketLookupPath,
	})

	if err != nil {
		return nil, err
	}

	return &S3Storage{
		client: client,
		bucket: bucket,
	}, nil
}

func (s *S3Storage) EnsureBucket(ctx context.Context) error {
	var last error

	for {
		attempt, cancel := context.WithTimeout(
			ctx,
			3*time.Second,
		)

		exists, err := s.client.BucketExists(
			attempt,
			s.bucket,
		)

		if err == nil && !exists {
			err = s.client.MakeBucket(
				attempt,
				s.bucket,
				minio.MakeBucketOptions{
					Region: "us-east-1",
				},
			)
		}

		cancel()

		if err == nil {
			return nil
		}

		last = err

		select {
		case <-ctx.Done():
			return fmt.Errorf(
				"S3 bucket %s not ready: %w (last error: %v)",
				s.bucket,
				ctx.Err(),
				last,
			)

		case <-time.After(time.Second):
		}
	}
}

func (s *S3Storage) WriteAudit(
	ctx context.Context,
	event models.AuditEvent,
) error {

	data, err := json.Marshal(event)

	if err != nil {
		return err
	}

	var suffix [16]byte

	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}

	key := fmt.Sprintf(
		"%s/%s-%d-%s.json",
		event.Action,
		event.Timestamp.UTC().Format("20060102T150405.000000000Z"),
		event.UserID,
		hex.EncodeToString(suffix[:]),
	)

	_, err = s.client.PutObject(
		ctx,
		s.bucket,
		key,
		bytes.NewReader(data),
		int64(len(data)),
		minio.PutObjectOptions{
			ContentType: "application/json",
		},
	)

	return err
}
