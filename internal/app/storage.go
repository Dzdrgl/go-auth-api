package app

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type ObjectStorage interface {
	PresignedPut(ctx context.Context, key, contentType string, ttl time.Duration) (string, error)
	Exists(ctx context.Context, key string) (bool, error)
	Stat(ctx context.Context, key string) (ObjectMeta, error)
	Delete(ctx context.Context, key string) error
	PublicURL(key string) *string
}

type ObjectMeta struct {
	Size         int64
	ContentType  string
	ETag         string
	LastModified time.Time
}

type MinioStorage struct {
	client     *minio.Client
	signer     *minio.Client // signs URLs with the address that clients can reach
	bucket     string
	publicBase string
}

func InitMinio(cfg *Config) (*MinioStorage, error) {
	client, err := newMinioClient(cfg, cfg.S3Endpoint)
	if err != nil {
		return nil, err
	}
	signer := client
	if cfg.S3PublicEndpoint != "" {
		if signer, err = newMinioClient(cfg, cfg.S3PublicEndpoint); err != nil {
			return nil, err
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	exists, err := client.BucketExists(ctx, cfg.S3Bucket)
	if err != nil {
		return nil, fmt.Errorf("check bucket: %w", err)
	}
	if !exists {
		if err := client.MakeBucket(ctx, cfg.S3Bucket, minio.MakeBucketOptions{Region: cfg.S3Region}); err != nil {
			return nil, fmt.Errorf("create bucket: %w", err)
		}
		// Avatars are public to read. Listing and writing stay closed.
		policy := fmt.Sprintf(`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::%s/users/*"]}]}`, cfg.S3Bucket)
		if err := client.SetBucketPolicy(ctx, cfg.S3Bucket, policy); err != nil {
			return nil, fmt.Errorf("set bucket policy: %w", err)
		}
	}
	return &MinioStorage{client: client, signer: signer, bucket: cfg.S3Bucket, publicBase: cfg.S3PublicBaseURL}, nil
}

func newMinioClient(cfg *Config, endpoint string) (*minio.Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	opts := &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.S3AccessKey, cfg.S3SecretKey, ""),
		Secure: u.Scheme == "https",
		Region: cfg.S3Region,
	}
	if cfg.S3UsePathStyle {
		opts.BucketLookup = minio.BucketLookupPath
	}
	return minio.New(u.Host, opts)
}

func (m *MinioStorage) Delete(ctx context.Context, key string) error {
	return m.client.RemoveObject(ctx, m.bucket, key, minio.RemoveObjectOptions{})
}

func (m *MinioStorage) PresignedPut(ctx context.Context, key, contentType string, ttl time.Duration) (string, error) {
	u, err := m.signer.PresignedPutObject(ctx, m.bucket, key, ttl)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func (m *MinioStorage) Exists(ctx context.Context, key string) (bool, error) {
	_, err := m.client.StatObject(ctx, m.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (m *MinioStorage) PublicURL(key string) *string {
	if m.publicBase == "" {
		return nil
	}
	u := fmt.Sprintf("%s/%s", m.publicBase, path.Clean(key))
	return &u
}

func (m *MinioStorage) Stat(ctx context.Context, key string) (ObjectMeta, error) {
	oi, err := m.client.StatObject(ctx, m.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return ObjectMeta{}, err
	}
	return ObjectMeta{
		Size:         oi.Size,
		ContentType:  oi.ContentType,
		ETag:         oi.ETag,
		LastModified: oi.LastModified,
	}, nil
}
