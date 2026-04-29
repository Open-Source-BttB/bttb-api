package storage

import (
	"context"
	"fmt"
	"io"
	"path"
	"strings"

	"bttb/utils"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type S3PublicUploader struct {
	Bucket         string
	Region         string
	PublicURLBase  string
	Endpoint       string
	ForcePathStyle bool
	Prefix         string
}

func NewS3PublicUploaderFromEnv() *S3PublicUploader {
	bucket := utils.GetEnv("EMAIL_IMAGES_S3_BUCKET", "")
	region := utils.GetEnv("EMAIL_IMAGES_S3_REGION", utils.GetEnv("AWS_REGION", utils.GetEnv("AWS_DEFAULT_REGION", "")))
	publicBase := utils.GetEnv("EMAIL_IMAGES_PUBLIC_URL_BASE", "")
	prefix := utils.GetEnv("EMAIL_IMAGES_S3_PREFIX", "")

	// Safety: endpoint overrides are for local/dev MinIO only.
	// In production, ignore these to avoid accidentally routing uploads to the wrong place.
	endpoint := ""
	forcePathStyle := false
	if utils.GetEnv("APP_ENV", "") != "production" {
		endpoint = utils.GetEnv("EMAIL_IMAGES_S3_ENDPOINT", "")
		forcePathStyle = utils.GetEnv("EMAIL_IMAGES_S3_FORCE_PATH_STYLE", "") == "true"

		// In dev, MinIO is expected. Fail fast if not configured to avoid silent AWS calls.
		if strings.TrimSpace(endpoint) == "" {
			panic("EMAIL_IMAGES_S3_ENDPOINT must be set in dev (MinIO). Example: http://bttb-s3:9000")
		}
		if !forcePathStyle {
			panic("EMAIL_IMAGES_S3_FORCE_PATH_STYLE must be true in dev (MinIO)")
		}
		if strings.TrimSpace(bucket) == "" {
			panic("EMAIL_IMAGES_S3_BUCKET must be set")
		}
		if strings.TrimSpace(publicBase) == "" {
			panic("EMAIL_IMAGES_PUBLIC_URL_BASE must be set in dev so returned URLs are browser-reachable (e.g. http://localhost:9000/email-images)")
		}
	}

	return &S3PublicUploader{
		Bucket:         bucket,
		Region:         region,
		PublicURLBase:  strings.TrimRight(publicBase, "/"),
		Endpoint:       strings.TrimRight(endpoint, "/"),
		ForcePathStyle: forcePathStyle,
		Prefix:         strings.Trim(prefix, "/"),
	}
}

func (u *S3PublicUploader) UploadPublicObject(ctx context.Context, key string, contentType string, body io.Reader, byteSize int64) (publicURL string, storageKey string, err error) {
	if u.Bucket == "" {
		return "", "", fmt.Errorf("EMAIL_IMAGES_S3_BUCKET is not set")
	}
	key = strings.TrimLeft(key, "/")
	if key == "" {
		return "", "", fmt.Errorf("storage key is required")
	}

	if u.Prefix != "" {
		storageKey = path.Join(u.Prefix, key)
	} else {
		storageKey = key
	}
	if storageKey == "" {
		return "", "", fmt.Errorf("storage key is required")
	}

	var loadOpts []func(*awsconfig.LoadOptions) error
	if u.Region != "" {
		loadOpts = append(loadOpts, awsconfig.WithRegion(u.Region))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, loadOpts...)
	if err != nil {
		return "", "", err
	}

	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		// Use the service-specific endpoint override (EndpointResolverV2-compatible).
		// This avoids the deprecated global endpoint resolution APIs.
		if u.Endpoint != "" {
			o.BaseEndpoint = aws.String(u.Endpoint)
		}
		if u.ForcePathStyle {
			o.UsePathStyle = true
		}
	})
	input := &s3.PutObjectInput{
		Bucket:      aws.String(u.Bucket),
		Key:         aws.String(storageKey),
		Body:        body,
		ContentType: aws.String(contentType),
		ACL:         types.ObjectCannedACLPublicRead,
	}
	if byteSize > 0 {
		input.ContentLength = aws.Int64(byteSize)
	}

	if _, err := client.PutObject(ctx, input); err != nil {
		return "", "", err
	}

	if u.PublicURLBase != "" {
		return u.PublicURLBase + "/" + storageKey, storageKey, nil
	}

	// Default to S3 virtual-hosted style URL.
	// Note: for MinIO, set EMAIL_IMAGES_PUBLIC_URL_BASE to the bucket URL (path-style).
	if u.Region != "" {
		return fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", u.Bucket, u.Region, storageKey), storageKey, nil
	}
	return fmt.Sprintf("https://%s.s3.amazonaws.com/%s", u.Bucket, storageKey), storageKey, nil
}
