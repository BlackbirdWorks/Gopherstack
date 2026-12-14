package opensearch

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
	s3backend "github.com/blackbirdworks/gopherstack/services/s3"
)

const s3BucketARNPrefix = ":::"

type siblingServices interface {
	GetS3Handler() service.Registerable
}

// SetAppConfig records the service.AppContext.Config for lazy sibling lookup.
func (b *InMemoryBackend) SetAppConfig(cfg any) {
	b.mu.Lock("SetAppConfig")
	defer b.mu.Unlock()

	b.appConfig = cfg
}

func (b *InMemoryBackend) s3Backend() (s3backend.StorageBackend, bool) {
	b.mu.RLock("s3Backend")
	cfg := b.appConfig
	b.mu.RUnlock()

	s, ok := cfg.(siblingServices)
	if !ok {
		return nil, false
	}

	h, ok := s.GetS3Handler().(*s3backend.S3Handler)
	if !ok || h == nil || h.Backend == nil {
		return nil, false
	}

	return h.Backend, true
}

func s3BucketName(bucket string) string {
	if _, name, ok := strings.Cut(bucket, s3BucketARNPrefix); ok {
		return name
	}

	return bucket
}

var errS3NotWired = errors.New("S3 is not wired")

var errBucketMissing = errors.New("bucket not found")

// listS3Keys returns every key under prefix; errS3NotWired when no S3 backend is reachable.
func (b *InMemoryBackend) listS3Keys(ctx context.Context, bucket, prefix string) ([]string, error) {
	backend, ok := b.s3Backend()
	if !ok {
		return nil, errS3NotWired
	}

	var (
		keys  []string
		token *string
	)

	for {
		out, err := backend.ListObjectsV2(ctx, &awss3.ListObjectsV2Input{
			Bucket: aws.String(s3BucketName(bucket)), Prefix: aws.String(prefix), ContinuationToken: token,
		})
		if err != nil {
			return nil, errBucketMissing
		}

		for _, o := range out.Contents {
			keys = append(keys, aws.ToString(o.Key))
		}

		if !aws.ToBool(out.IsTruncated) || out.NextContinuationToken == nil {
			return keys, nil
		}

		token = out.NextContinuationToken
	}
}

func (b *InMemoryBackend) readS3Object(ctx context.Context, bucket, key string) ([]byte, error) {
	backend, ok := b.s3Backend()
	if !ok {
		return nil, errS3NotWired
	}

	out, err := backend.GetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(s3BucketName(bucket)), Key: aws.String(key),
	})
	if err != nil || out.Body == nil {
		return nil, errBucketMissing
	}

	defer out.Body.Close()

	return io.ReadAll(out.Body)
}

var errNoDocuments = errors.New("object holds no JSON documents")

// parseDocuments reads a JSON array or newline-delimited JSON objects.
func parseDocuments(body []byte) ([]map[string]any, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, errNoDocuments
	}

	if trimmed[0] == '[' {
		var docs []map[string]any
		if err := json.Unmarshal(trimmed, &docs, jsonx.V1()); err != nil {
			return nil, err
		}

		return docs, nil
	}

	var docs []map[string]any

	sc := bufio.NewScanner(bytes.NewReader(trimmed))
	sc.Buffer(make([]byte, 0, s3ScanBufferBytes), len(trimmed)+1)

	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}

		var doc map[string]any
		if err := json.Unmarshal(line, &doc, jsonx.V1()); err != nil {
			return nil, err
		}

		docs = append(docs, doc)
	}

	return docs, sc.Err()
}
