package eventbridge_test

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/schemas"
	schemastypes "github.com/aws/aws-sdk-go-v2/service/schemas/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSchemasTags(t *testing.T) {
	t.Parallel()

	const content = `{"openapi":"3.0.0","info":{"version":"1.0.0","title":"E"},"paths":{},` +
		`"components":{"schemas":{"E":{"type":"object"}}}}`

	tests := []struct {
		create func(t *testing.T, c *schemas.Client) string
		name   string
	}{
		{
			name: "registry",
			create: func(t *testing.T, c *schemas.Client) string {
				t.Helper()
				out, err := c.CreateRegistry(t.Context(), &schemas.CreateRegistryInput{
					RegistryName: aws.String("tag-reg"),
					Tags:         map[string]string{"seed": "1"},
				})
				require.NoError(t, err)

				return aws.ToString(out.RegistryArn)
			},
		},
		{
			name: "schema",
			create: func(t *testing.T, c *schemas.Client) string {
				t.Helper()
				_, err := c.CreateRegistry(
					t.Context(),
					&schemas.CreateRegistryInput{RegistryName: aws.String("tag-reg")},
				)
				require.NoError(t, err)
				out, err := c.CreateSchema(t.Context(), &schemas.CreateSchemaInput{
					RegistryName: aws.String("tag-reg"),
					SchemaName:   aws.String("tag-schema"),
					Type:         schemastypes.TypeOpenApi3,
					Content:      aws.String(content),
					Tags:         map[string]string{"seed": "1"},
				})
				require.NoError(t, err)

				return aws.ToString(out.SchemaArn)
			},
		},
		{
			name: "discoverer",
			create: func(t *testing.T, c *schemas.Client) string {
				t.Helper()
				out, err := c.CreateDiscoverer(t.Context(), &schemas.CreateDiscovererInput{
					SourceArn: aws.String("arn:aws:events:us-east-1:000000000000:event-bus/tag-bus"),
					Tags:      map[string]string{"seed": "1"},
				})
				require.NoError(t, err)

				return aws.ToString(out.DiscovererArn)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestSchemasClient(t, newTestSchemasHandler(t))
			arn := tt.create(t, c)

			_, err := c.TagResource(t.Context(), &schemas.TagResourceInput{
				ResourceArn: aws.String(arn),
				Tags:        map[string]string{"env": "dev", "team": "a"},
			})
			require.NoError(t, err)

			listed, err := c.ListTagsForResource(t.Context(), &schemas.ListTagsForResourceInput{
				ResourceArn: aws.String(arn),
			})
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"seed": "1", "env": "dev", "team": "a"}, listed.Tags)

			_, err = c.UntagResource(t.Context(), &schemas.UntagResourceInput{
				ResourceArn: aws.String(arn),
				TagKeys:     []string{"seed", "team"},
			})
			require.NoError(t, err)

			listed, err = c.ListTagsForResource(t.Context(), &schemas.ListTagsForResourceInput{
				ResourceArn: aws.String(arn),
			})
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"env": "dev"}, listed.Tags)
		})
	}

	t.Run("not found", func(t *testing.T) {
		t.Parallel()

		c := newTestSchemasClient(t, newTestSchemasHandler(t))
		_, err := c.ListTagsForResource(t.Context(), &schemas.ListTagsForResourceInput{
			ResourceArn: aws.String("arn:aws:schemas:us-east-1:000000000000:registry/missing"),
		})
		var nf *schemastypes.NotFoundException
		require.ErrorAs(t, err, &nf)
	})

	t.Run("unknown kind", func(t *testing.T) {
		t.Parallel()

		c := newTestSchemasClient(t, newTestSchemasHandler(t))
		_, err := c.TagResource(t.Context(), &schemas.TagResourceInput{
			ResourceArn: aws.String("arn:aws:schemas:us-east-1:000000000000:widget/x"),
			Tags:        map[string]string{"a": "b"},
		})
		var br *schemastypes.BadRequestException
		require.ErrorAs(t, err, &br)
	})

	t.Run("too many", func(t *testing.T) {
		t.Parallel()

		c := newTestSchemasClient(t, newTestSchemasHandler(t))
		out, err := c.CreateRegistry(t.Context(), &schemas.CreateRegistryInput{RegistryName: aws.String("many")})
		require.NoError(t, err)

		tags := map[string]string{}
		for i := range 51 {
			tags[string(rune('a'+i%26))+string(rune('a'+i/26))] = "v"
		}

		_, err = c.TagResource(t.Context(), &schemas.TagResourceInput{ResourceArn: out.RegistryArn, Tags: tags})
		var br *schemastypes.BadRequestException
		require.ErrorAs(t, err, &br)
	})
}
