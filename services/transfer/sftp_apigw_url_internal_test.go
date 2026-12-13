package transfer

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIGatewayConfigURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		user    string
		want    string
		wantErr bool
	}{
		{
			name: "plain",
			user: "alice",
			want: "https://abc.execute-api.us-east-1.amazonaws.com/prod/servers/s-1/users/alice/config" +
				"?protocol=SFTP&sourceIp=10.0.0.1",
		},
		{
			name: "escapes",
			user: "a b/c%d",
			want: "https://abc.execute-api.us-east-1.amazonaws.com/prod/servers/s-1/users/a%20b%2Fc%25d/config" +
				"?protocol=SFTP&sourceIp=10.0.0.1",
		},
		{name: "dot dot", user: "..", wantErr: true},
		{name: "dot", user: ".", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := apiGatewayConfigURL(
				"https://abc.execute-api.us-east-1.amazonaws.com/prod", "s-1", tt.user, "10.0.0.1")
			if tt.wantErr {
				require.ErrorIs(t, err, errSFTPDenied)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
