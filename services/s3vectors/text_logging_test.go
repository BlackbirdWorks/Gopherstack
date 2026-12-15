package s3vectors_test

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	sdk "github.com/aws/aws-sdk-go-v2/service/s3vectors"
	"github.com/aws/aws-sdk-go-v2/service/s3vectors/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/s3vectors"
)

var errTargetEncrypted = errors.New("target is encrypted")

type fakeLogTargets struct{ err error }

func (f fakeLogTargets) CheckLogTarget(string, string) error { return f.err }

func TestVectorBucketLogging(t *testing.T) {
	t.Parallel()

	logging := func(target, prefix string, src types.PartitionDateSource) *types.VectorBucketLoggingStatus {
		le := &types.LoggingEnabled{TargetBucket: aws.String(target), TargetPrefix: aws.String(prefix)}
		if src == "" {
			src = types.PartitionDateSourceDeliveryTime
		}

		{
			le.TargetObjectKeyFormat = &types.TargetObjectKeyFormat{
				PartitionedPrefix: &types.PartitionedPrefix{PartitionDateSource: src},
			}
		}

		return &types.VectorBucketLoggingStatus{LoggingEnabled: le}
	}

	tests := []struct {
		name    string
		status  *types.VectorBucketLoggingStatus
		checker error
		code    string
	}{
		{name: "enabled", status: logging("logs", "vb/", "")},
		{name: "partitioned", status: logging("logs", "vb/", types.PartitionDateSourceEventTime)},
		{name: "disabled", status: &types.VectorBucketLoggingStatus{}},
		{name: "no target", status: logging("", "p/", ""), code: "ValidationException"},
		{name: "bad target", status: logging("logs", "", ""), checker: errTargetEncrypted, code: "ValidationException"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			f.backend.SetLogTargetChecker(fakeLogTargets{err: tt.checker})
			f.bucket(t, "vbucket")

			empty, err := f.client.GetVectorBucketLogging(t.Context(), &sdk.GetVectorBucketLoggingInput{
				VectorBucketName: aws.String("vbucket"),
			})
			require.NoError(t, err)
			require.NotNil(t, empty.VectorBucketLoggingStatus)
			assert.Nil(t, empty.VectorBucketLoggingStatus.LoggingEnabled)

			_, err = f.client.PutVectorBucketLogging(t.Context(), &sdk.PutVectorBucketLoggingInput{
				VectorBucketName: aws.String("vbucket"), VectorBucketLoggingStatus: tt.status,
			})
			if tt.code != "" {
				require.Error(t, err)
				assert.Equal(t, tt.code, apiCode(err))

				return
			}

			require.NoError(t, err)

			got, err := f.client.GetVectorBucketLogging(t.Context(), &sdk.GetVectorBucketLoggingInput{
				VectorBucketName: aws.String("vbucket"),
			})
			require.NoError(t, err)
			assert.Equal(t, tt.status.LoggingEnabled, got.VectorBucketLoggingStatus.LoggingEnabled)
		})
	}
}

func TestVectorBucketLoggingMissingBucket(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	_, err := f.client.GetVectorBucketLogging(t.Context(), &sdk.GetVectorBucketLoggingInput{
		VectorBucketName: aws.String("nope"),
	})
	require.Error(t, err)
	assert.Equal(t, "NotFoundException", apiCode(err))
}

func (f *fixture) enhancedIndex(t *testing.T) {
	t.Helper()

	const bucket, name = "vbucket", "index1"

	f.bucket(t, bucket)

	_, err := f.client.PutVectorBucketDefaultIndexMode(t.Context(), &sdk.PutVectorBucketDefaultIndexModeInput{
		VectorBucketName: aws.String(bucket), DefaultIndexMode: types.IndexModeEnhanced,
	})
	require.NoError(t, err)
	f.index(t, bucket, name, "euclidean", 2)
}

func textCfg(key string, lang types.LanguageCode) types.TextSearchConfiguration {
	return types.TextSearchConfiguration{MetadataKey: aws.String(key), Language: lang}
}

func TestUpdateMetadataConfiguration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		setup  func(*testing.T, *fixture)
		in     func(arn string) *sdk.UpdateMetadataConfigurationInput
		code   string
		wantTS int
	}{
		{
			name: "add",
			in: func(string) *sdk.UpdateMetadataConfigurationInput {
				return &sdk.UpdateMetadataConfigurationInput{Add: &types.MetadataConfigurationAdd{
					TextSearchConfigurations: []types.TextSearchConfiguration{textCfg("title", types.LanguageCodeEn)},
				}}
			},
			wantTS: 1,
		},
		{
			name: "both",
			in: func(string) *sdk.UpdateMetadataConfigurationInput {
				return &sdk.UpdateMetadataConfigurationInput{
					Add: &types.MetadataConfigurationAdd{
						TextSearchConfigurations: []types.TextSearchConfiguration{textCfg("a", "")},
					},
					Delete: &types.MetadataConfigurationDelete{
						TextSearchConfigurations: []types.TextSearchConfigurationKey{{MetadataKey: aws.String("a")}},
					},
				}
			},
			code: "ValidationException",
		},
		{
			name: "neither",
			in:   func(string) *sdk.UpdateMetadataConfigurationInput { return &sdk.UpdateMetadataConfigurationInput{} },
			code: "ValidationException",
		},
		{
			name: "bad language",
			in: func(string) *sdk.UpdateMetadataConfigurationInput {
				return &sdk.UpdateMetadataConfigurationInput{Add: &types.MetadataConfigurationAdd{
					TextSearchConfigurations: []types.TextSearchConfiguration{textCfg("a", "xx")},
				}}
			},
			code: "ValidationException",
		},
		{
			name: "duplicate add",
			setup: func(t *testing.T, f *fixture) {
				t.Helper()
				_, err := f.client.UpdateMetadataConfiguration(t.Context(), &sdk.UpdateMetadataConfigurationInput{
					VectorBucketName: aws.String("vbucket"), IndexName: aws.String("index1"),
					Add: &types.MetadataConfigurationAdd{
						TextSearchConfigurations: []types.TextSearchConfiguration{textCfg("title", "")},
					},
				})
				require.NoError(t, err)
			},
			in: func(string) *sdk.UpdateMetadataConfigurationInput {
				return &sdk.UpdateMetadataConfigurationInput{Add: &types.MetadataConfigurationAdd{
					TextSearchConfigurations: []types.TextSearchConfiguration{textCfg("title", "")},
				}}
			},
			code: "ConflictException",
		},
		{
			name: "delete",
			setup: func(t *testing.T, f *fixture) {
				t.Helper()
				_, err := f.client.UpdateMetadataConfiguration(t.Context(), &sdk.UpdateMetadataConfigurationInput{
					VectorBucketName: aws.String("vbucket"), IndexName: aws.String("index1"),
					Add: &types.MetadataConfigurationAdd{
						TextSearchConfigurations: []types.TextSearchConfiguration{textCfg("title", "")},
					},
				})
				require.NoError(t, err)
			},
			in: func(string) *sdk.UpdateMetadataConfigurationInput {
				return &sdk.UpdateMetadataConfigurationInput{Delete: &types.MetadataConfigurationDelete{
					TextSearchConfigurations: []types.TextSearchConfigurationKey{{MetadataKey: aws.String("title")}},
				}}
			},
		},
		{
			name: "delete missing",
			in: func(string) *sdk.UpdateMetadataConfigurationInput {
				return &sdk.UpdateMetadataConfigurationInput{Delete: &types.MetadataConfigurationDelete{
					TextSearchConfigurations: []types.TextSearchConfigurationKey{{MetadataKey: aws.String("title")}},
				}}
			},
			code: "NotFoundException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			f.enhancedIndex(t)

			if tt.setup != nil {
				tt.setup(t, f)
			}

			in := tt.in("")
			in.VectorBucketName, in.IndexName = aws.String("vbucket"), aws.String("index1")

			out, err := f.client.UpdateMetadataConfiguration(t.Context(), in)
			if tt.code != "" {
				require.Error(t, err)
				assert.Equal(t, tt.code, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.Contains(t, aws.ToString(out.IndexArn), "bucket/vbucket/index/index1")

			got, err := f.client.GetIndex(t.Context(), &sdk.GetIndexInput{
				VectorBucketName: aws.String("vbucket"), IndexName: aws.String("index1"),
			})
			require.NoError(t, err)

			var n int
			if got.Index.MetadataConfiguration != nil {
				n = len(got.Index.MetadataConfiguration.TextSearchConfigurations)
			}

			assert.Equal(t, tt.wantTS, n)
		})
	}
}

func TestTextSearchBackfillAndQuery(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	var offset atomic.Int64

	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	f.backend.SetClock(func() time.Time { return base.Add(time.Duration(offset.Load())) })

	f.enhancedIndex(t)
	f.put(t, "vbucket", "index1",
		vec("a", map[string]any{"title": "red fox jumps over the lazy dog"}, 0, 0),
		vec("b", map[string]any{"title": "the quick red fox"}, 1, 1),
		vec("c", map[string]any{"title": "green turtle"}, 5, 5),
	)

	_, err := f.client.UpdateMetadataConfiguration(t.Context(), &sdk.UpdateMetadataConfigurationInput{
		VectorBucketName: aws.String("vbucket"),
		IndexName:        aws.String("index1"),
		Add: &types.MetadataConfigurationAdd{
			TextSearchConfigurations: []types.TextSearchConfiguration{textCfg("title", "en")},
		},
	})
	require.NoError(t, err)

	q := func(vector []float32) (*sdk.QueryVectorsOutput, error) {
		in := &sdk.QueryVectorsInput{
			VectorBucketName: aws.String("vbucket"), IndexName: aws.String("index1"), TopK: aws.Int32(5),
			QueryTexts:     []types.QueryText{{MetadataKey: aws.String("title"), Text: aws.String("red fox")}},
			ReturnScores:   true,
			ReturnDistance: true,
		}
		if vector != nil {
			in.QueryVector = &types.VectorDataMemberFloat32{Value: vector}
		}

		return f.client.QueryVectors(t.Context(), in)
	}

	_, err = q(nil)
	require.Error(t, err, "still building")
	assert.Equal(t, "ValidationException", apiCode(err))

	got, err := f.client.GetIndex(t.Context(), &sdk.GetIndexInput{
		VectorBucketName: aws.String("vbucket"), IndexName: aws.String("index1"),
	})
	require.NoError(t, err)
	assert.Equal(t, types.AnalyzerStatusBuilding, got.Index.MetadataConfiguration.TextSearchConfigurations[0].Status)

	offset.Store(int64(time.Minute))

	got, err = f.client.GetIndex(t.Context(), &sdk.GetIndexInput{
		VectorBucketName: aws.String("vbucket"), IndexName: aws.String("index1"),
	})
	require.NoError(t, err)
	assert.Equal(t, types.AnalyzerStatusActive, got.Index.MetadataConfiguration.TextSearchConfigurations[0].Status)

	textOnly, err := q(nil)
	require.NoError(t, err)
	require.Len(t, textOnly.Vectors, 2)
	assert.Equal(t, "b", aws.ToString(textOnly.Vectors[0].Key), "shorter doc scores higher")
	assert.Equal(t, "a", aws.ToString(textOnly.Vectors[1].Key))
	require.NotNil(t, textOnly.Vectors[0].Scores)
	assert.Equal(t, "title", aws.ToString(textOnly.Vectors[0].Scores.Bm25Scores[0].MetadataKey))
	assert.Greater(t, aws.ToFloat32(textOnly.Vectors[0].Scores.Bm25Scores[0].Score), float32(0))
	assert.Nil(t, textOnly.Vectors[0].Scores.Fused)

	hybrid, err := q([]float32{5, 5})
	require.NoError(t, err)
	require.Len(t, hybrid.Vectors, 3)

	for _, v := range hybrid.Vectors {
		require.NotNil(t, v.Scores.Fused)
		require.NotNil(t, v.Scores.VectorDistance)
	}

	assert.Equal(t, "b", aws.ToString(hybrid.Vectors[0].Key))
}

func TestQueryTextsValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts []types.QueryText
	}{
		{name: "unconfigured key", texts: []types.QueryText{{MetadataKey: aws.String("nope"), Text: aws.String("x")}}},
		{name: "duplicate key", texts: []types.QueryText{
			{MetadataKey: aws.String("title"), Text: aws.String("x")},
			{MetadataKey: aws.String("title"), Text: aws.String("y")},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			f.enhancedIndex(t)

			_, err := f.client.UpdateMetadataConfiguration(t.Context(), &sdk.UpdateMetadataConfigurationInput{
				VectorBucketName: aws.String("vbucket"),
				IndexName:        aws.String("index1"),
				Add: &types.MetadataConfigurationAdd{
					TextSearchConfigurations: []types.TextSearchConfiguration{textCfg("title", "")},
				},
			})
			require.NoError(t, err)

			_, err = f.client.QueryVectors(t.Context(), &sdk.QueryVectorsInput{
				VectorBucketName: aws.String(
					"vbucket",
				),
				IndexName:  aws.String("index1"),
				TopK:       aws.Int32(3),
				QueryTexts: tt.texts,
			})
			require.Error(t, err)
			assert.Equal(t, "ValidationException", apiCode(err))
		})
	}
}

func TestCreateIndexTextSearch(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.bucket(t, "vbucket")

	_, err := f.client.PutVectorBucketDefaultIndexMode(t.Context(), &sdk.PutVectorBucketDefaultIndexModeInput{
		VectorBucketName: aws.String("vbucket"), DefaultIndexMode: types.IndexModeEnhanced,
	})
	require.NoError(t, err)

	_, err = f.client.CreateIndex(t.Context(), &sdk.CreateIndexInput{
		VectorBucketName: aws.String("vbucket"), IndexName: aws.String("index1"), DataType: types.DataTypeFloat32,
		Dimension: aws.Int32(2), DistanceMetric: types.DistanceMetricCosine,
		MetadataConfiguration: &types.MetadataConfiguration{
			TextSearchConfigurations: []types.TextSearchConfiguration{textCfg("body", types.LanguageCodeFr)},
		},
	})
	require.NoError(t, err)

	got, err := f.client.GetIndex(t.Context(), &sdk.GetIndexInput{
		VectorBucketName: aws.String("vbucket"), IndexName: aws.String("index1"),
	})
	require.NoError(t, err)
	require.Len(t, got.Index.MetadataConfiguration.TextSearchConfigurations, 1)
	assert.Equal(t, types.LanguageCodeFr, got.Index.MetadataConfiguration.TextSearchConfigurations[0].Language)
	assert.Equal(t, types.AnalyzerStatusActive, got.Index.MetadataConfiguration.TextSearchConfigurations[0].Status)
}

func TestLoggingAndTextSearchSnapshot(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.enhancedIndex(t)

	_, err := f.client.PutVectorBucketLogging(t.Context(), &sdk.PutVectorBucketLoggingInput{
		VectorBucketName: aws.String("vbucket"),
		VectorBucketLoggingStatus: &types.VectorBucketLoggingStatus{
			LoggingEnabled: &types.LoggingEnabled{
				TargetBucket: aws.String("logs"), TargetPrefix: aws.String("p/"),
				TargetObjectKeyFormat: &types.TargetObjectKeyFormat{
					PartitionedPrefix: &types.PartitionedPrefix{
						PartitionDateSource: types.PartitionDateSourceEventTime,
					},
				},
			},
		},
	})
	require.NoError(t, err)

	_, err = f.client.UpdateMetadataConfiguration(t.Context(), &sdk.UpdateMetadataConfigurationInput{
		VectorBucketName: aws.String("vbucket"),
		IndexName:        aws.String("index1"),
		Add: &types.MetadataConfigurationAdd{
			TextSearchConfigurations: []types.TextSearchConfiguration{textCfg("t", "de")},
		},
	})
	require.NoError(t, err)

	snap := f.backend.Snapshot(t.Context())

	g := newFixture(t)
	require.NoError(t, g.backend.Restore(t.Context(), snap))

	lg, err := g.client.GetVectorBucketLogging(
		t.Context(),
		&sdk.GetVectorBucketLoggingInput{VectorBucketName: aws.String("vbucket")},
	)
	require.NoError(t, err)
	assert.Equal(t, "logs", aws.ToString(lg.VectorBucketLoggingStatus.LoggingEnabled.TargetBucket))

	ix, err := g.client.GetIndex(
		t.Context(),
		&sdk.GetIndexInput{VectorBucketName: aws.String("vbucket"), IndexName: aws.String("index1")},
	)
	require.NoError(t, err)
	assert.Equal(t, "t", aws.ToString(ix.Index.MetadataConfiguration.TextSearchConfigurations[0].MetadataKey))
}

var _ s3vectors.LogTargetChecker = fakeLogTargets{}
