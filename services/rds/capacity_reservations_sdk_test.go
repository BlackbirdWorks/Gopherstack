package rds_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	rdssdk "github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/rds"
)

func createReservation(t *testing.T, c *rdssdk.Client) *types.DBCapacityReservation {
	t.Helper()

	out, err := c.CreateDBCapacityReservation(t.Context(), &rdssdk.CreateDBCapacityReservationInput{
		DBCapacityReservationName:   aws.String("res-a"),
		DBInstanceClass:             aws.String("db.r6g.large"),
		Engine:                      aws.String("postgres"),
		AvailabilityZones:           []string{"us-east-1a", "us-east-1b"},
		CapacityPerAvailabilityZone: aws.Int32(3),
		Tags:                        []types.Tag{{Key: aws.String("k"), Value: aws.String("v")}},
	})
	require.NoError(t, err)

	return out.DBCapacityReservation
}

func TestDBCapacityReservation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		run  func(t *testing.T, backend *rds.InMemoryBackend, client *rdssdk.Client)
		name string
	}{
		{name: "create describe filter", run: func(t *testing.T, backend *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			r := createReservation(t, c)
			assert.Equal(t, "active", string(r.State))
			assert.Contains(t, aws.ToString(r.DBCapacityReservationIdentifier), "dbcr-")
			assert.EqualValues(t, 3, aws.ToInt32(r.ReservedCapacityPerAvailabilityZone))
			require.Len(t, r.AvailableCapacityPerAvailabilityZoneList, 2)
			assert.EqualValues(t, 3, aws.ToInt32(r.AvailableCapacityPerAvailabilityZoneList[0].AvailableCapacity))
			require.Len(t, r.TagList, 1)

			_, err := backend.CreateDBInstance("i1", "postgres", "db.r6g.large", "db", "admin", "", 20,
				rds.DBInstanceOptions{AvailabilityZone: "us-east-1a"})
			require.NoError(t, err)

			d, err := c.DescribeDBCapacityReservations(t.Context(), &rdssdk.DescribeDBCapacityReservationsInput{
				Filters: []types.Filter{{Name: aws.String("engine"), Values: []string{"postgres"}}},
			})
			require.NoError(t, err)
			require.Len(t, d.DBCapacityReservations, 1)
			assert.EqualValues(
				t,
				2,
				aws.ToInt32(d.DBCapacityReservations[0].AvailableCapacityPerAvailabilityZoneList[0].AvailableCapacity),
			)

			d, err = c.DescribeDBCapacityReservations(t.Context(), &rdssdk.DescribeDBCapacityReservationsInput{
				Filters: []types.Filter{{Name: aws.String("engine"), Values: []string{"mysql"}}},
			})
			require.NoError(t, err)
			assert.Empty(t, d.DBCapacityReservations)

			_, err = c.DescribeDBCapacityReservations(t.Context(), &rdssdk.DescribeDBCapacityReservationsInput{
				Filters: []types.Filter{{Name: aws.String("bogus"), Values: []string{"x"}}},
			})
			assert.Equal(t, "InvalidParameterValue", apiErrCode(t, err))
		}},
		{name: "create validation", run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			createReservation(t, c)
			base := func() *rdssdk.CreateDBCapacityReservationInput {
				return &rdssdk.CreateDBCapacityReservationInput{
					DBCapacityReservationName:   aws.String("res-b"),
					DBInstanceClass:             aws.String("db.r6g.large"),
					Engine:                      aws.String("postgres"),
					AvailabilityZones:           []string{"us-east-1a"},
					CapacityPerAvailabilityZone: aws.Int32(1),
				}
			}
			tests := []struct {
				mutate func(in *rdssdk.CreateDBCapacityReservationInput)
				want   string
			}{
				{
					func(in *rdssdk.CreateDBCapacityReservationInput) { in.DBCapacityReservationName = aws.String("res-a") },
					"DBCapacityReservationAlreadyExists",
				},
				{
					func(in *rdssdk.CreateDBCapacityReservationInput) { in.DBCapacityReservationName = aws.String("dbcr-x") },
					"InvalidParameterValue",
				},
				{func(in *rdssdk.CreateDBCapacityReservationInput) {
					in.DBCapacityReservationName = aws.String("Bad_Name")
				}, "InvalidParameterValue"},
				{
					func(in *rdssdk.CreateDBCapacityReservationInput) { in.AvailabilityZones = []string{"a", "a"} },
					"InvalidParameterValue",
				},
				{
					func(in *rdssdk.CreateDBCapacityReservationInput) { in.LicenseModel = aws.String("license-included") },
					"DBCapacityReservationUnsupported",
				},
				{
					func(in *rdssdk.CreateDBCapacityReservationInput) { in.CommitmentDuration = aws.Int64(1209600) },
					"InvalidParameterCombination",
				},
				{
					func(in *rdssdk.CreateDBCapacityReservationInput) { in.EndDate = aws.Time(time.Now().Add(-time.Hour)) },
					"InvalidParameterValue",
				},
			}
			for _, tc := range tests {
				in := base()
				tc.mutate(in)
				_, err := c.CreateDBCapacityReservation(t.Context(), in)
				assert.Equal(t, tc.want, apiErrCode(t, err))
			}
		}},
		{name: "commitment blocks cancel", run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			start := time.Now().AddDate(0, 0, 10)
			out, err := c.CreateDBCapacityReservation(t.Context(), &rdssdk.CreateDBCapacityReservationInput{
				DBCapacityReservationName:   aws.String("res-c"),
				DBInstanceClass:             aws.String("db.r6g.large"),
				Engine:                      aws.String("postgres"),
				AvailabilityZones:           []string{"us-east-1a"},
				CapacityPerAvailabilityZone: aws.Int32(1),
				StartDate:                   aws.Time(start),
				CommitmentDuration:          aws.Int64(1209600),
			})
			require.NoError(t, err)
			r := out.DBCapacityReservation
			assert.Equal(t, "scheduled", string(r.State))
			require.NotNil(t, r.CommitmentInfo)
			assert.EqualValues(t, 1, aws.ToInt32(r.CommitmentInfo.CommittedCapacityPerAvailabilityZone))

			_, err = c.ModifyDBCapacityReservation(t.Context(), &rdssdk.ModifyDBCapacityReservationInput{
				DBCapacityReservationIdentifier: r.DBCapacityReservationIdentifier,
				CapacityPerAvailabilityZone:     aws.Int32(2),
			})
			assert.Equal(t, "InvalidDBCapacityReservationState", apiErrCode(t, err))
		}},
		{name: "modify and cancel", run: func(t *testing.T, _ *rds.InMemoryBackend, c *rdssdk.Client) {
			t.Helper()

			r := createReservation(t, c)
			_, err := c.ModifyDBCapacityReservation(t.Context(), &rdssdk.ModifyDBCapacityReservationInput{
				DBCapacityReservationIdentifier: r.DBCapacityReservationIdentifier,
			})
			assert.Equal(t, "InvalidParameterCombination", apiErrCode(t, err))

			end := time.Now().AddDate(0, 1, 0)
			mod, err := c.ModifyDBCapacityReservation(t.Context(), &rdssdk.ModifyDBCapacityReservationInput{
				DBCapacityReservationIdentifier: aws.String("res-a"),
				CapacityPerAvailabilityZone:     aws.Int32(5),
				EndDateType:                     types.EndDateType("limited"),
				EndDate:                         aws.Time(end),
			})
			require.NoError(t, err)
			assert.EqualValues(t, 5, aws.ToInt32(mod.DBCapacityReservation.ReservedCapacityPerAvailabilityZone))
			assert.WithinDuration(t, end, aws.ToTime(mod.DBCapacityReservation.EndDate), time.Second)

			can, err := c.CancelDBCapacityReservation(t.Context(), &rdssdk.CancelDBCapacityReservationInput{
				DBCapacityReservationIdentifier: r.DBCapacityReservationIdentifier,
			})
			require.NoError(t, err)
			assert.Equal(t, "cancelled", string(can.DBCapacityReservation.State))

			_, err = c.CancelDBCapacityReservation(t.Context(), &rdssdk.CancelDBCapacityReservationInput{
				DBCapacityReservationIdentifier: r.DBCapacityReservationIdentifier,
			})
			assert.Equal(t, "InvalidDBCapacityReservationState", apiErrCode(t, err))
			_, err = c.CancelDBCapacityReservation(t.Context(), &rdssdk.CancelDBCapacityReservationInput{
				DBCapacityReservationIdentifier: aws.String("missing"),
			})
			assert.Equal(t, "DBCapacityReservationNotFound", apiErrCode(t, err))
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			backend, client := newRealClientBackendAndClient(t)
			tt.run(t, backend, client)
		})
	}
}
