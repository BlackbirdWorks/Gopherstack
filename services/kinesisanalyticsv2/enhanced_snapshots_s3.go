package kinesisanalyticsv2

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	s3backend "github.com/blackbirdworks/gopherstack/services/s3"
)

const (
	snapshotMetadataKey    = "_metadata"
	snapshotPayloadKey     = "state"
	snapshotManifestFormat = "kinesisanalyticsv2-enhanced-snapshot/1"
	snapshotMaxReadBytes   = 64 << 20

	failS3Unavailable   = "S3Unavailable"
	failNoSuchBucket    = "NoSuchBucket"
	failNoSuchKey       = "NoSuchKey"
	failInvalidMetadata = "InvalidSnapshotMetadata"
	failPayloadMismatch = "SnapshotPayloadMismatch"
	failS3Error         = "InternalFailure"
)

type snapshotManifest struct {
	Format               string `json:"format"`
	SnapshotName         string `json:"snapshotName"`
	SnapshotARN          string `json:"snapshotArn"`
	SnapshotFormat       string `json:"snapshotFormat"`
	ApplicationARN       string `json:"applicationArn,omitempty"`
	RuntimeEnvironment   string `json:"runtimeEnvironment,omitempty"`
	CreatedAt            string `json:"createdAt"`
	ExportedAt           string `json:"exportedAt"`
	PayloadKey           string `json:"payloadKey"`
	PayloadSHA256        string `json:"payloadSha256"`
	ApplicationVersionID int64  `json:"applicationVersionId,omitempty"`
	PayloadSize          int64  `json:"payloadSize"`
}

type snapshotPayload struct {
	SnapshotName string `json:"snapshotName"`
	Description  string `json:"description,omitempty"`
	CreatedAt    string `json:"createdAt"`
	State        string `json:"state"`
}

type snapshotError struct {
	code string
	msg  string
}

func (f *snapshotError) Error() string { return f.code + ": " + f.msg }

func s3Failure(err error, what string) *snapshotError {
	code := failS3Error

	switch {
	case errors.Is(err, s3backend.ErrNoSuchBucket):
		code = failNoSuchBucket
	case errors.Is(err, s3backend.ErrNoSuchKey):
		code = failNoSuchKey
	}

	return &snapshotError{code: code, msg: what + ": " + err.Error()}
}

func bucketOfARN(bucketARN string) string {
	return bucketARN[strings.LastIndex(bucketARN, ":")+1:]
}

func snapshotObjectKey(prefix, name string) string {
	base := strings.TrimSuffix(prefix, "/")
	if base == "" {
		return name
	}

	return base + "/" + name
}

func (b *InMemoryBackend) pendingSnapshotOps(now time.Time) bool {
	b.mu.RLock("pendingSnapshotOps")
	defer b.mu.RUnlock()

	for _, op := range b.snapshotOperations.All() {
		if op.needsSettle(now) {
			return true
		}
	}

	return false
}

func (o *SnapshotOperation) needsSettle(now time.Time) bool {
	return !o.Settled && (o.Operation == snapOpExport || o.Operation == snapOpImport) && !now.Before(o.SettleAt)
}

// settleSnapshotOps performs the S3 work of every export or import whose delay has elapsed.
func (b *InMemoryBackend) settleSnapshotOps(ctx context.Context) {
	now := time.Now().UTC()
	if !b.pendingSnapshotOps(now) {
		return
	}

	store, wired := b.s3Backend()

	b.mu.Lock("settleSnapshotOps")
	defer b.mu.Unlock()

	for _, op := range b.snapshotOperations.All() {
		if !op.needsSettle(now) {
			continue
		}

		op.Settled = true

		s, ok := b.enhancedSnapshots.Get(enhancedSnapshotKey(op.Region, op.SnapshotName))
		if !ok {
			continue
		}

		var (
			size int64
			err  *snapshotError
		)

		switch {
		case !wired:
			err = &snapshotError{code: failS3Unavailable, msg: "emulated S3 is not available"}
		case op.Operation == snapOpExport:
			size, err = exportSnapshotObjects(ctx, store, s, op)
		default:
			size, err = importSnapshotObjects(ctx, store, s, op)
		}

		if err != nil {
			op.FailureCode, op.FailureMessage = err.code, err.msg
			s.Failed = s.Failed || op.Operation == snapOpImport

			continue
		}

		op.SizeBytes = size
		if op.Operation == snapOpExport && s.SizeBytes == 0 || op.Operation == snapOpImport {
			s.SizeBytes = size
		}
	}
}

func exportSnapshotObjects(
	ctx context.Context, store s3backend.StorageBackend, s *EnhancedSnapshot, op *SnapshotOperation,
) (int64, *snapshotError) {
	bucket := bucketOfARN(op.DstBucketARN)

	if _, err := store.HeadBucket(ctx, &awss3.HeadBucketInput{Bucket: aws.String(bucket)}); err != nil {
		return 0, s3Failure(err, "destination bucket "+bucket)
	}

	payload, err := json.Marshal(snapshotPayload{
		SnapshotName: s.Name,
		Description:  s.Description,
		CreatedAt:    s.CreatedAt.Format(time.RFC3339Nano),
		State:        "snapshot-state/" + s.ARN,
	}, jsonx.V1())
	if err != nil {
		return 0, &snapshotError{code: failS3Error, msg: err.Error()}
	}

	sum := sha256.Sum256(payload)

	manifest, err := json.Marshal(snapshotManifest{
		Format:               snapshotManifestFormat,
		SnapshotName:         s.Name,
		SnapshotARN:          s.ARN,
		SnapshotFormat:       s.Format,
		ApplicationARN:       s.SourceApplicationARN,
		ApplicationVersionID: s.SourceApplicationVersion,
		RuntimeEnvironment:   s.RuntimeEnvironment,
		CreatedAt:            s.CreatedAt.Format(time.RFC3339Nano),
		ExportedAt:           op.SettleAt.Format(time.RFC3339Nano),
		PayloadKey:           snapshotPayloadKey,
		PayloadSize:          int64(len(payload)),
		PayloadSHA256:        hex.EncodeToString(sum[:]),
	}, jsonx.V1())
	if err != nil {
		return 0, &snapshotError{code: failS3Error, msg: err.Error()}
	}

	for _, obj := range []struct {
		name string
		body []byte
	}{{snapshotPayloadKey, payload}, {snapshotMetadataKey, manifest}} {
		_, putErr := store.PutObject(ctx, &awss3.PutObjectInput{
			Bucket:        aws.String(bucket),
			Key:           aws.String(snapshotObjectKey(op.ExportedPrefix, obj.name)),
			Body:          io.NopCloser(bytes.NewReader(obj.body)),
			ContentLength: aws.Int64(int64(len(obj.body))),
			ContentType:   aws.String("application/json"),
		})
		if putErr != nil {
			return 0, s3Failure(putErr, "write "+obj.name)
		}
	}

	return int64(len(payload) + len(manifest)), nil
}

func readSnapshotObject(
	ctx context.Context, store s3backend.StorageBackend, bucket, key string,
) ([]byte, *snapshotError) {
	out, err := store.GetObject(ctx, &awss3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)})
	if err != nil {
		return nil, s3Failure(err, "read "+key)
	}

	defer out.Body.Close()

	data, err := io.ReadAll(io.LimitReader(out.Body, snapshotMaxReadBytes))
	if err != nil {
		return nil, s3Failure(err, "read "+key)
	}

	return data, nil
}

func importSnapshotObjects(
	ctx context.Context, store s3backend.StorageBackend, s *EnhancedSnapshot, op *SnapshotOperation,
) (int64, *snapshotError) {
	bucket := bucketOfARN(op.SrcBucketARN)

	if _, err := store.HeadBucket(ctx, &awss3.HeadBucketInput{Bucket: aws.String(bucket)}); err != nil {
		return 0, s3Failure(err, "source bucket "+bucket)
	}

	raw, fail := readSnapshotObject(ctx, store, bucket, snapshotObjectKey(op.SrcKeyPrefix, snapshotMetadataKey))
	if fail != nil {
		return 0, fail
	}

	var m snapshotManifest
	if err := json.Unmarshal(raw, &m, jsonx.V1()); err != nil || m.Format != snapshotManifestFormat ||
		m.PayloadKey == "" || m.PayloadSHA256 == "" {
		return 0, &snapshotError{
			code: failInvalidMetadata,
			msg:  snapshotMetadataKey + " is not a valid snapshot manifest",
		}
	}

	payload, fail := readSnapshotObject(ctx, store, bucket, snapshotObjectKey(op.SrcKeyPrefix, m.PayloadKey))
	if fail != nil {
		return 0, fail
	}

	sum := sha256.Sum256(payload)
	if int64(len(payload)) != m.PayloadSize || hex.EncodeToString(sum[:]) != m.PayloadSHA256 {
		return 0, &snapshotError{code: failPayloadMismatch, msg: "snapshot payload does not match its manifest"}
	}

	s.SourceApplicationARN = m.ApplicationARN
	s.SourceApplicationVersion = m.ApplicationVersionID

	return int64(len(raw) + len(payload)), nil
}
