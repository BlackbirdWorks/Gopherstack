package app

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	s3sdk "github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/blackbirdworks/gopherstack/pkgs/service"
	gluebackend "github.com/blackbirdworks/gopherstack/services/glue"
	s3backend "github.com/blackbirdworks/gopherstack/services/s3"
	s3tablesbackend "github.com/blackbirdworks/gopherstack/services/s3tables"
)

var _ s3tablesbackend.MigrationSource = (*s3TablesMigrationSource)(nil)

// s3TablesMigrationSource lets S3 Tables migrations read Glue tables and their S3 data, and write reports to S3.
type s3TablesMigrationSource struct {
	glue      *gluebackend.Handler
	s3        *s3backend.InMemoryBackend
	accountID string
}

// wireS3TablesIntegrations wires S3 Tables to S3 and, for migrations, Glue.
func wireS3TablesIntegrations(byName map[string]service.Registerable) {
	wireS3TablesS3(byName["S3tables"], byName["S3"])
	wireS3TablesMigrations(byName["S3tables"], byName["Glue"], byName["S3"])
}

// wireS3TablesMigrations connects S3 Tables migrations to Glue and S3.
func wireS3TablesMigrations(s3tablesReg, glueReg, s3Reg service.Registerable) {
	tablesH, ok := s3tablesReg.(*s3tablesbackend.Handler)
	if !ok {
		return
	}

	glueH, ok := glueReg.(*gluebackend.Handler)
	if !ok {
		return
	}

	s3H, ok := s3Reg.(*s3backend.S3Handler)
	if !ok {
		return
	}

	s3Bk, ok := s3H.Backend.(*s3backend.InMemoryBackend)
	if !ok {
		return
	}

	tablesH.SetMigrationSource(&s3TablesMigrationSource{glue: glueH, s3: s3Bk, accountID: tablesH.AccountID})
}

func (s *s3TablesMigrationSource) GlueTable(
	region, catalogID, database, table string,
) (*s3tablesbackend.SourceTable, error) {
	if catalogID != "" && catalogID != s.accountID {
		return nil, s3tablesbackend.ErrSourceNotFound
	}

	bk, ok := s.glue.BackendFor(region).(*gluebackend.InMemoryBackend)
	if !ok {
		return nil, s3tablesbackend.ErrSourceNotFound
	}

	t, err := bk.GetTable(database, table)
	if err != nil || t == nil {
		return nil, s3tablesbackend.ErrSourceNotFound
	}

	out := &s3tablesbackend.SourceTable{
		Location:      t.StorageDescriptor.Location,
		Format:        glueTableFormat(t),
		Columns:       sourceColumns(t.StorageDescriptor.Columns),
		PartitionKeys: sourceColumns(t.PartitionKeys),
	}

	if parts, pErr := bk.GetPartitions(database, table); pErr == nil {
		out.Partitions = int64(len(parts))
	}

	out.Objects, err = s.listSourceObjects(t.StorageDescriptor.Location)
	if err != nil {
		return nil, err
	}

	return out, nil
}

func glueTableFormat(t *gluebackend.Table) string {
	probe := strings.ToLower(t.StorageDescriptor.InputFormat + " " + t.Parameters["classification"])
	if t.StorageDescriptor.SerdeInfo != nil {
		probe += " " + strings.ToLower(t.StorageDescriptor.SerdeInfo.SerializationLibrary)
	}

	if strings.Contains(probe, "parquet") {
		return "parquet"
	}

	return "other"
}

func sourceColumns(cols []gluebackend.Column) []s3tablesbackend.SourceColumn {
	out := make([]s3tablesbackend.SourceColumn, 0, len(cols))
	for _, c := range cols {
		out = append(out, s3tablesbackend.SourceColumn{Name: c.Name, Type: c.Type, Comment: c.Comment})
	}

	return out
}

func (s *s3TablesMigrationSource) listSourceObjects(location string) ([]s3tablesbackend.SourceObject, error) {
	rest, ok := strings.CutPrefix(location, "s3://")
	if !ok {
		return nil, nil
	}

	bucket, prefix, _ := strings.Cut(rest, "/")
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	var (
		objs  []s3tablesbackend.SourceObject
		token *string
	)

	for {
		out, err := s.s3.ListObjectsV2(context.Background(), &s3sdk.ListObjectsV2Input{
			Bucket: aws.String(bucket), Prefix: aws.String(prefix), ContinuationToken: token,
		})
		if err != nil {
			return nil, fmt.Errorf("list source objects: %w", err)
		}

		for _, o := range out.Contents {
			objs = append(objs, s3tablesbackend.SourceObject{Key: aws.ToString(o.Key), Size: aws.ToInt64(o.Size)})
		}

		if !aws.ToBool(out.IsTruncated) || out.NextContinuationToken == nil {
			return objs, nil
		}

		token = out.NextContinuationToken
	}
}

func (s *s3TablesMigrationSource) WriteReport(_, bucket, key string, body []byte) error {
	_, err := s.s3.PutObject(context.Background(), &s3sdk.PutObjectInput{
		Bucket: aws.String(bucket), Key: aws.String(key), Body: bytes.NewReader(body),
		ContentType: aws.String("application/json"),
	})

	return err
}
