package kinesisanalyticsv2_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	kinesisanalyticsv2sdk "github.com/aws/aws-sdk-go-v2/service/kinesisanalyticsv2"
	kav2types "github.com/aws/aws-sdk-go-v2/service/kinesisanalyticsv2/types"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/pkgs/service"
	"github.com/blackbirdworks/gopherstack/services/kinesisanalyticsv2"
	s3backend "github.com/blackbirdworks/gopherstack/services/s3"
)

const (
	testBucket   = "snapshot-bucket"
	manifestKind = "kinesisanalyticsv2-enhanced-snapshot/1"
)

type fakeS3Config struct{ h *s3backend.S3Handler }

func (f fakeS3Config) GetS3Handler() service.Registerable { return f.h }

func wireEnhancedS3(t *testing.T, b *kinesisanalyticsv2.InMemoryBackend) s3backend.StorageBackend {
	t.Helper()

	store := s3backend.NewInMemoryBackend(nil)
	_, err := store.CreateBucket(t.Context(), &awss3.CreateBucketInput{Bucket: aws.String(testBucket)})
	require.NoError(t, err)

	b.SetAppConfig(fakeS3Config{h: s3backend.NewHandler(store)})

	return store
}

func putObject(t *testing.T, store s3backend.StorageBackend, key string, body []byte) {
	t.Helper()

	_, err := store.PutObject(t.Context(), &awss3.PutObjectInput{
		Bucket: aws.String(testBucket), Key: aws.String(key), Body: bytes.NewReader(body),
		ContentLength: aws.Int64(int64(len(body))),
	})
	require.NoError(t, err)
}

func getObject(t *testing.T, store s3backend.StorageBackend, bucket, key string) []byte {
	t.Helper()

	out, err := store.GetObject(t.Context(), &awss3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)})
	require.NoError(t, err)

	defer out.Body.Close()

	data, err := io.ReadAll(out.Body)
	require.NoError(t, err)

	return data
}

func listKeys(t *testing.T, store s3backend.StorageBackend, bucket, prefix string) []string {
	t.Helper()

	out, err := store.ListObjectsV2(t.Context(), &awss3.ListObjectsV2Input{
		Bucket: aws.String(bucket), Prefix: aws.String(prefix),
	})
	require.NoError(t, err)

	keys := make([]string, 0, len(out.Contents))
	for _, o := range out.Contents {
		keys = append(keys, aws.ToString(o.Key))
	}

	return keys
}

func putSnapshotArtifact(t *testing.T, store s3backend.StorageBackend, prefix string) {
	t.Helper()

	body := []byte(`{"state":"seed"}`)
	sum := sha256.Sum256(body)

	meta, err := json.Marshal(map[string]any{
		"format":        manifestKind,
		"snapshotName":  "seed",
		"payloadKey":    "state",
		"payloadSize":   len(body),
		"payloadSha256": hex.EncodeToString(sum[:]),
	}, jsonx.V1())
	require.NoError(t, err)

	putObject(t, store, prefix+"state", body)
	putObject(t, store, prefix+"_metadata", meta)
}

func importFrom(bucket, prefix string) *kinesisanalyticsv2sdk.ImportSnapshotInput {
	return &kinesisanalyticsv2sdk.ImportSnapshotInput{
		SnapshotName: aws.String("imp"),
		ImportSourceConfiguration: &kav2types.ImportSourceConfiguration{
			ImportRoleArn: aws.String(testRoleARN),
			SourceType:    kav2types.StorageLocationTypeS3,
			SourceS3PrefixLocation: &kav2types.S3PrefixLocation{
				BucketARN: aws.String("arn:aws:s3:::" + bucket), KeyPrefix: aws.String(prefix),
			},
		},
	}
}

func exportTo(bucket, prefix string) *kav2types.ExportDestinationConfiguration {
	return &kav2types.ExportDestinationConfiguration{
		DestinationType: kav2types.StorageLocationTypeS3,
		ExportRoleArn:   aws.String(testRoleARN),
		DestinationS3PrefixLocation: &kav2types.S3PrefixLocation{
			BucketARN: aws.String("arn:aws:s3:::" + bucket), KeyPrefix: aws.String(prefix),
		},
	}
}

func TestSnapshotImportSettles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		seed       func(*testing.T, s3backend.StorageBackend)
		bucket     string
		prefix     string
		wantSnap   kav2types.SnapshotStatus
		wantOp     kav2types.SnapshotOperationStatus
		wantCode   string
		wantSize   bool
		noS3Wiring bool
	}{
		{
			name:   "valid artifact",
			bucket: testBucket,
			prefix: "src/",
			seed: func(t *testing.T, s3 s3backend.StorageBackend) {
				t.Helper()
				putSnapshotArtifact(t, s3, "src/")
			},
			wantSnap: kav2types.SnapshotStatusReady,
			wantOp:   kav2types.SnapshotOperationStatusSuccessful,
			wantSize: true,
		},
		{
			name: "empty prefix", bucket: testBucket, prefix: "nothing/",
			wantSnap: kav2types.SnapshotStatusFailed, wantOp: kav2types.SnapshotOperationStatusFailed,
			wantCode: "NoSuchKey",
		},
		{
			name: "missing bucket", bucket: "absent-bucket", prefix: "src/",
			wantSnap: kav2types.SnapshotStatusFailed, wantOp: kav2types.SnapshotOperationStatusFailed,
			wantCode: "NoSuchBucket",
		},
		{
			name: "invalid manifest", bucket: testBucket, prefix: "bad/",
			seed: func(t *testing.T, s3 s3backend.StorageBackend) {
				t.Helper()
				putObject(t, s3, "bad/_metadata", []byte("not json"))
			},
			wantSnap: kav2types.SnapshotStatusFailed, wantOp: kav2types.SnapshotOperationStatusFailed,
			wantCode: "InvalidSnapshotMetadata",
		},
		{
			name: "missing payload", bucket: testBucket, prefix: "nopay/",
			seed: func(t *testing.T, s3 s3backend.StorageBackend) {
				t.Helper()
				putSnapshotArtifact(t, s3, "nopay/")
				_, err := s3.DeleteObject(t.Context(), &awss3.DeleteObjectInput{
					Bucket: aws.String(testBucket), Key: aws.String("nopay/state"),
				})
				require.NoError(t, err)
			},
			wantSnap: kav2types.SnapshotStatusFailed, wantOp: kav2types.SnapshotOperationStatusFailed,
			wantCode: "NoSuchKey",
		},
		{
			name: "tampered payload", bucket: testBucket, prefix: "tamper/",
			seed: func(t *testing.T, s3 s3backend.StorageBackend) {
				t.Helper()
				putSnapshotArtifact(t, s3, "tamper/")
				putObject(t, s3, "tamper/state", []byte("changed"))
			},
			wantSnap: kav2types.SnapshotStatusFailed, wantOp: kav2types.SnapshotOperationStatusFailed,
			wantCode: "SnapshotPayloadMismatch",
		},
		{
			name: "s3 not wired", bucket: testBucket, prefix: "src/", noS3Wiring: true,
			wantSnap: kav2types.SnapshotStatusFailed, wantOp: kav2types.SnapshotOperationStatusFailed,
			wantCode: "S3Unavailable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				backend := kinesisanalyticsv2.NewInMemoryBackend(kav2RTAccountID, kav2RTRegion)
				backend.SetLifecycleDelay(enhancedDelay)

				if !tt.noS3Wiring {
					store := wireEnhancedS3(t, backend)
					if tt.seed != nil {
						tt.seed(t, store)
					}
				}

				client := newEnhancedSDK(t, backend)
				ctx := t.Context()

				acc, err := client.ImportSnapshot(ctx, importFrom(tt.bucket, tt.prefix))
				require.NoError(t, err)

				time.Sleep(enhancedDelay)

				desc, err := client.DescribeSnapshot(ctx, &kinesisanalyticsv2sdk.DescribeSnapshotInput{
					SnapshotName: aws.String("imp"),
				})
				require.NoError(t, err)
				assert.Equal(t, tt.wantSnap, desc.SnapshotInfoDetails.SnapshotStatus)
				assert.Equal(t, tt.wantSize, desc.SnapshotInfoDetails.SnapshotSizeInBytes > 0)

				op, err := client.DescribeSnapshotOperation(ctx, &kinesisanalyticsv2sdk.DescribeSnapshotOperationInput{
					SnapshotName: aws.String("imp"), SnapshotOperationId: acc.SnapshotOperationId,
				})
				require.NoError(t, err)

				d := op.SnapshotOperationInfoDetails
				assert.Equal(t, tt.wantOp, d.SnapshotOperationStatus)
				assert.NotNil(t, d.EndTime)

				if tt.wantCode == "" {
					assert.Nil(t, d.SnapshotOperationFailureDetails)

					return
				}

				require.NotNil(t, d.SnapshotOperationFailureDetails)
				assert.Equal(t, tt.wantCode, aws.ToString(d.SnapshotOperationFailureDetails.ErrorInfo.ErrorCode))
				assert.NotEmpty(t, aws.ToString(d.SnapshotOperationFailureDetails.ErrorInfo.ErrorString))
			})
		})
	}
}

func TestSnapshotExportWritesArtifact(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		bucket   string
		wantCode string
		unwire   bool
	}{
		{name: "writes objects", bucket: testBucket},
		{name: "missing bucket", bucket: "absent-bucket", wantCode: "NoSuchBucket"},
		{name: "s3 not wired", bucket: testBucket, wantCode: "S3Unavailable", unwire: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				backend := kinesisanalyticsv2.NewInMemoryBackend(kav2RTAccountID, kav2RTRegion)
				backend.SetLifecycleDelay(enhancedDelay)

				store := wireEnhancedS3(t, backend)

				client := newEnhancedSDK(t, backend)
				ctx := t.Context()

				startEnhancedApp(t, client, kav2types.RuntimeEnvironmentFlink120,
					kav2types.SnapshotModeEnhancedSnapshots, true)
				time.Sleep(enhancedDelay)

				_, err := client.CreateSnapshot(ctx, &kinesisanalyticsv2sdk.CreateSnapshotInput{
					ApplicationName: aws.String(enhancedAppRun), SnapshotName: aws.String("imp"),
				})
				require.NoError(t, err)

				time.Sleep(enhancedDelay)

				if tt.unwire {
					backend.SetAppConfig(nil)
				}

				exp, err := client.ExportSnapshot(ctx, &kinesisanalyticsv2sdk.ExportSnapshotInput{
					SnapshotName:                   aws.String("imp"),
					ExportDestinationConfiguration: exportTo(tt.bucket, "out"),
				})
				require.NoError(t, err)

				time.Sleep(enhancedDelay)

				op, err := client.DescribeSnapshotOperation(ctx, &kinesisanalyticsv2sdk.DescribeSnapshotOperationInput{
					SnapshotName: aws.String("imp"), SnapshotOperationId: exp.SnapshotOperationId,
				})
				require.NoError(t, err)

				d := op.SnapshotOperationInfoDetails
				if tt.wantCode != "" {
					assert.Equal(t, kav2types.SnapshotOperationStatusFailed, d.SnapshotOperationStatus)
					require.NotNil(t, d.SnapshotOperationFailureDetails)
					assert.Equal(t, tt.wantCode, aws.ToString(d.SnapshotOperationFailureDetails.ErrorInfo.ErrorCode))

					return
				}

				assert.Equal(t, kav2types.SnapshotOperationStatusSuccessful, d.SnapshotOperationStatus)

				prefix := aws.ToString(d.SnapshotDestinationLocationDescription.S3PrefixLocation.ExportedPrefix)
				assert.Equal(t, "out/imp/"+aws.ToString(exp.SnapshotOperationId)+"/", prefix)
				assert.ElementsMatch(t,
					[]string{prefix + "_metadata", prefix + "state"}, listKeys(t, store, testBucket, prefix))

				manifest := getObject(t, store, testBucket, prefix+"_metadata")

				var m map[string]any
				require.NoError(t, json.Unmarshal(manifest, &m, jsonx.V1()))
				assert.Equal(t, "imp", m["snapshotName"])
				assert.Equal(t, manifestKind, m["format"])
				assert.NotEmpty(t, m["snapshotArn"])

				written := int64(len(manifest) + len(getObject(t, store, testBucket, prefix+"state")))

				desc, err := client.DescribeSnapshot(ctx, &kinesisanalyticsv2sdk.DescribeSnapshotInput{
					SnapshotName: aws.String("imp"),
				})
				require.NoError(t, err)
				assert.Equal(t, written, desc.SnapshotInfoDetails.SnapshotSizeInBytes)

				re := importFrom(testBucket, prefix)
				re.SnapshotName = aws.String("again")
				_, err = client.ImportSnapshot(ctx, re)
				require.NoError(t, err)

				time.Sleep(enhancedDelay)

				again, err := client.DescribeSnapshot(ctx, &kinesisanalyticsv2sdk.DescribeSnapshotInput{
					SnapshotName: aws.String("again"),
				})
				require.NoError(t, err)
				assert.Equal(t, kav2types.SnapshotStatusReady, again.SnapshotInfoDetails.SnapshotStatus)
				assert.Equal(t, written, again.SnapshotInfoDetails.SnapshotSizeInBytes)
			})
		})
	}
}

func TestSnapshotDeleteFailedImport(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		backend := kinesisanalyticsv2.NewInMemoryBackend(kav2RTAccountID, kav2RTRegion)
		backend.SetLifecycleDelay(enhancedDelay)
		wireEnhancedS3(t, backend)

		client := newEnhancedSDK(t, backend)
		ctx := t.Context()

		_, err := client.ImportSnapshot(ctx, importFrom(testBucket, "empty/"))
		require.NoError(t, err)

		time.Sleep(enhancedDelay)

		desc, err := client.DescribeSnapshot(ctx, &kinesisanalyticsv2sdk.DescribeSnapshotInput{
			SnapshotName: aws.String("imp"),
		})
		require.NoError(t, err)
		require.Equal(t, kav2types.SnapshotStatusFailed, desc.SnapshotInfoDetails.SnapshotStatus)

		_, err = client.ExportSnapshot(ctx, &kinesisanalyticsv2sdk.ExportSnapshotInput{
			SnapshotName:                   aws.String("imp"),
			ExportDestinationConfiguration: exportTo(testBucket, "out"),
		})
		require.Error(t, err)
		assert.Equal(t, "ResourceInUseException", apiCode(t, err))

		_, err = client.DeleteSnapshot(ctx, &kinesisanalyticsv2sdk.DeleteSnapshotInput{
			SnapshotName: aws.String(
				"imp",
			), SnapshotCreationTimestamp: desc.SnapshotInfoDetails.SnapshotCreationTimestamp,
		})
		require.NoError(t, err)
	})
}

func TestSnapshotOutcomePersists(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		prefix   string
		wantSnap kav2types.SnapshotStatus
		wantCode string
	}{
		{name: "failed import", prefix: "empty/", wantSnap: kav2types.SnapshotStatusFailed, wantCode: "NoSuchKey"},
		{name: "good import", prefix: "in/", wantSnap: kav2types.SnapshotStatusReady},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend, client := newEnhancedClient(t, 0)
			acc, err := client.ImportSnapshot(t.Context(), importFrom(testBucket, tt.prefix))
			require.NoError(t, err)

			desc, err := client.DescribeSnapshot(t.Context(), &kinesisanalyticsv2sdk.DescribeSnapshotInput{
				SnapshotName: aws.String("imp"),
			})
			require.NoError(t, err)
			require.Equal(t, tt.wantSnap, desc.SnapshotInfoDetails.SnapshotStatus)

			restored, restoredClient := newEnhancedClient(t, 0)
			require.NoError(t, restored.Restore(t.Context(), backend.Snapshot(t.Context())))

			got, err := restoredClient.DescribeSnapshot(t.Context(), &kinesisanalyticsv2sdk.DescribeSnapshotInput{
				SnapshotName: aws.String("imp"),
			})
			require.NoError(t, err)
			assert.Equal(t, tt.wantSnap, got.SnapshotInfoDetails.SnapshotStatus)
			assert.Equal(t, desc.SnapshotInfoDetails.SnapshotSizeInBytes, got.SnapshotInfoDetails.SnapshotSizeInBytes)

			op, err := restoredClient.DescribeSnapshotOperation(t.Context(),
				&kinesisanalyticsv2sdk.DescribeSnapshotOperationInput{
					SnapshotName: aws.String("imp"), SnapshotOperationId: acc.SnapshotOperationId,
				})
			require.NoError(t, err)

			if tt.wantCode == "" {
				assert.Nil(t, op.SnapshotOperationInfoDetails.SnapshotOperationFailureDetails)

				return
			}

			require.NotNil(t, op.SnapshotOperationInfoDetails.SnapshotOperationFailureDetails)
			assert.Equal(t, tt.wantCode,
				aws.ToString(op.SnapshotOperationInfoDetails.SnapshotOperationFailureDetails.ErrorInfo.ErrorCode))
		})
	}
}
