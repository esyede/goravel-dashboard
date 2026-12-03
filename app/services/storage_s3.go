package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// The "s3" stream adapter: S3 and S3-compatible disks (R2, MinIO, ...)
// streamed through the AWS SDK with the disk's own settings.

// S3PartSize is the multipart chunk; smaller files go in one PUT.
var S3PartSize int64 = 64 << 20

type s3Stream struct {
	client *s3.Client
	bucket string
}

func newS3Stream(name string) (StreamDisk, error) {
	return newS3StreamWith(name, func(key string) string { return diskConfig(name, key) })
}

// newS3StreamWith streams the bucket cfg describes (the disk's config keys).
func newS3StreamWith(name string, cfg func(key string) string) (StreamDisk, error) {
	if cfg("bucket") == "" {
		return nil, fmt.Errorf("disk %q: stream s3 needs a bucket", name)
	}
	options := s3.Options{
		Region:       cfg("region"),
		Credentials:  aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(cfg("key"), cfg("secret"), cfg("token"))),
		UsePathStyle: cfg("use_path_style") != "false",
	}
	if endpoint := cfg("endpoint"); endpoint != "" {
		options.BaseEndpoint = aws.String(endpoint)
	}

	return &s3Stream{client: s3.New(options), bucket: cfg("bucket")}, nil
}

func (r *s3Stream) Open(key string) (io.ReadCloser, int64, error) {
	out, err := r.client.GetObject(context.Background(), &s3.GetObjectInput{Bucket: aws.String(r.bucket), Key: aws.String(key)})
	var missing *types.NoSuchKey
	if errors.As(err, &missing) {
		return nil, 0, errUploadMissing
	}
	if err != nil {
		return nil, 0, err
	}

	return out.Body, aws.ToInt64(out.ContentLength), nil
}

func (r *s3Stream) PutFile(key string, file *os.File, size int64) error {
	if size <= S3PartSize {
		_, err := r.client.PutObject(context.Background(), &s3.PutObjectInput{
			Bucket: aws.String(r.bucket), Key: aws.String(key), Body: file, ContentLength: aws.Int64(size),
		})
		return err
	}

	return r.multipart(key, file, size)
}

// multipart uploads file in parts (each a section of the file, so memory
// stays flat); a failed upload is aborted so the bucket keeps no parts.
func (r *s3Stream) multipart(key string, file *os.File, size int64) error {
	ctx := context.Background()
	created, err := r.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{Bucket: aws.String(r.bucket), Key: aws.String(key)})
	if err != nil {
		return err
	}
	abort := func(cause error) error {
		_, _ = r.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: aws.String(r.bucket), Key: aws.String(key), UploadId: created.UploadId})
		return cause
	}

	parts := []types.CompletedPart{}
	for number, offset := int32(1), int64(0); offset < size; number, offset = number+1, offset+S3PartSize {
		length := min(S3PartSize, size-offset)
		part, err := r.client.UploadPart(ctx, &s3.UploadPartInput{
			Bucket: aws.String(r.bucket), Key: aws.String(key), UploadId: created.UploadId,
			PartNumber: aws.Int32(number), Body: io.NewSectionReader(file, offset, length), ContentLength: aws.Int64(length),
		})
		if err != nil {
			return abort(fmt.Errorf("upload part %d: %w", number, err))
		}
		parts = append(parts, types.CompletedPart{ETag: part.ETag, PartNumber: aws.Int32(number)})
	}
	if _, err := r.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket: aws.String(r.bucket), Key: aws.String(key), UploadId: created.UploadId,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
	}); err != nil {
		return abort(err)
	}

	return nil
}
