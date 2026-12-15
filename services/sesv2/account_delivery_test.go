package sesv2_test

import (
	"testing"

	sesv2sdk "github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/sesv2"
)

func TestPutAccountDeliveryAttributes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		mode    types.AccountSharedPoolDeliveryMode
		want    types.AccountSharedPoolDeliveryMode
		wantErr bool
	}{
		{
			name: "regional",
			mode: types.AccountSharedPoolDeliveryModeRegional,
			want: types.AccountSharedPoolDeliveryModeRegional,
		},
		{
			name: "global",
			mode: types.AccountSharedPoolDeliveryModeGlobal,
			want: types.AccountSharedPoolDeliveryModeGlobal,
		},
		{name: "unknown", mode: types.AccountSharedPoolDeliveryMode("EVERYWHERE"), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newRoundTripClient(t, sesv2.NewHandler(sesv2.NewInMemoryBackend()))

			before, err := client.GetAccount(t.Context(), &sesv2sdk.GetAccountInput{})
			require.NoError(t, err)
			assert.Equal(
				t,
				types.AccountSharedPoolDeliveryModeGlobal,
				before.DeliveryAttributes.SharedPoolDeliveryMode,
				"default",
			)

			_, err = client.PutAccountDeliveryAttributes(t.Context(), &sesv2sdk.PutAccountDeliveryAttributesInput{
				SharedPoolDeliveryMode: tt.mode,
			})
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)

			after, err := client.GetAccount(t.Context(), &sesv2sdk.GetAccountInput{})
			require.NoError(t, err)
			assert.Equal(t, tt.want, after.DeliveryAttributes.SharedPoolDeliveryMode)
		})
	}
}
