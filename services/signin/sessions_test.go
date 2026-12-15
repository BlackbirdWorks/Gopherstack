package signin_test

import (
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	signinsdk "github.com/aws/aws-sdk-go-v2/service/signin"
	"github.com/aws/aws-sdk-go-v2/service/signin/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/services/signin"
)

const (
	rootArn     = "arn:aws:iam::" + testAccount + ":root"
	accountStar = "arn:aws:iam::" + testAccount + ":*"
	otherAcct   = "999999999999"
)

func login(t *testing.T, f *fixture, c *signinsdk.Client) string {
	t.Helper()

	out, err := c.CreateOAuth2Token(
		t.Context(),
		tokenInput("authorization_code", func(b *types.CreateOAuth2TokenRequestBody) {
			b.Code, b.RedirectUri, b.CodeVerifier = aws.String(
				f.authCode(t),
			), aws.String(
				testRedir,
			), aws.String(
				verifier,
			)
		}),
	)
	require.NoError(t, err)

	return aws.ToString(out.TokenOutput.RefreshToken)
}

func listAll(t *testing.T, c *signinsdk.Client, in *signinsdk.ListSessionsInput) []types.Session {
	t.Helper()

	out, err := c.ListSessions(t.Context(), in)
	require.NoError(t, err)

	return out.Items
}

func TestListSessions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input    func(first, second types.Session) *signinsdk.ListSessionsInput
		name     string
		caller   string
		wantCode string
		want     int
	}{
		{
			name:  "own",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput { return &signinsdk.ListSessionsInput{} },
			want:  2,
		},
		{
			name: "root principal",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{PrincipalArn: aws.String(rootArn)}
			},
			want: 2,
		},
		{
			name: "account wildcard",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{PrincipalArn: aws.String(accountStar)}
			},
			want: 2,
		},
		{
			name: "other user",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{
					PrincipalArn: aws.String("arn:aws:iam::" + testAccount + ":user/bob"),
				}
			},
		},
		{
			name: "foreign account principal",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{PrincipalArn: aws.String("arn:aws:iam::" + otherAcct + ":*")}
			},
			wantCode: "AccessDeniedException",
		},
		{
			name: "bad principal",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{PrincipalArn: aws.String("bob")}
			},
			wantCode: "ValidationException",
		},
		{
			name: "client filter",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{ClientId: aws.String(testClient)}
			},
			want: 2,
		},
		{
			name: "other client",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{ClientId: aws.String("arn:aws:signin:::devtools/other")}
			},
		},
		{
			name: "issued after",
			input: func(_, second types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{IssuedAfter: second.IssuedAt}
			},
			want: 1,
		},
		{
			name: "issued before",
			input: func(_, second types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{IssuedBefore: second.IssuedAt}
			},
			want: 1,
		},
		{
			name: "revoked status",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{Status: types.SessionStatusRevoked}
			},
		},
		{
			name: "active status",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{Status: types.SessionStatusActive}
			},
			want: 2,
		},
		{
			name:   "other account sees none",
			caller: otherAcct,
			input:  func(_, _ types.Session) *signinsdk.ListSessionsInput { return &signinsdk.ListSessionsInput{} },
		},
		{
			name: "max results too large",
			input: func(_, _ types.Session) *signinsdk.ListSessionsInput {
				return &signinsdk.ListSessionsInput{MaxResults: aws.Int32(101)}
			},
			wantCode: "ValidationException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			c := f.self(t)

			login(t, f, c)
			f.clock.advance(time.Minute)
			login(t, f, c)

			all := listAll(t, c, &signinsdk.ListSessionsInput{})
			require.Len(t, all, 2)

			who := c
			if tt.caller != "" {
				who = f.client(t, tt.caller)
			}

			out, err := who.ListSessions(t.Context(), tt.input(all[0], all[1]))
			if tt.wantCode != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.Len(t, out.Items, tt.want)
		})
	}
}

func TestListSessionsPaging(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	c := f.self(t)

	for range 3 {
		login(t, f, c)
		f.clock.advance(time.Second)
	}

	seen := map[string]bool{}
	token := (*string)(nil)

	for range 5 {
		out, err := c.ListSessions(
			t.Context(),
			&signinsdk.ListSessionsInput{MaxResults: aws.Int32(2), NextToken: token},
		)
		require.NoError(t, err)

		for _, s := range out.Items {
			seen[aws.ToString(s.SessionArn)] = true
		}

		if out.NextToken == nil {
			break
		}

		token = out.NextToken
	}

	assert.Len(t, seen, 3)

	_, err := c.ListSessions(t.Context(), &signinsdk.ListSessionsInput{NextToken: aws.String("%%bad")})
	require.Error(t, err)
	assert.Equal(t, "ValidationException", apiCode(err))
}

func TestGetSession(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	c := f.self(t)
	login(t, f, c)

	items := listAll(t, c, &signinsdk.ListSessionsInput{})
	require.Len(t, items, 1)
	arn := items[0].SessionArn

	got, err := c.GetSession(t.Context(), &signinsdk.GetSessionInput{SessionArn: arn})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(arn), aws.ToString(got.SessionArn))
	assert.Equal(t, rootArn, aws.ToString(got.PrincipalArn))
	assert.Equal(t, testClient, aws.ToString(got.ClientId))
	assert.Equal(t, types.ClientTypeCli, got.ClientType)
	assert.Equal(t, types.SessionStatusActive, got.Status)
	assert.Equal(t, testRegion, aws.ToString(got.IssuedInRegion))
	assert.Equal(t, aws.ToInt64(got.IssuedAt)+int64(12*time.Hour/time.Second), aws.ToInt64(got.ExpiresAt))
	assert.NotEmpty(t, aws.ToString(got.UserAgent))
	assert.Equal(t, aws.ToInt64(got.IssuedAt), aws.ToInt64(got.LastUsedAt))

	byWildcard, err := c.GetSession(t.Context(), &signinsdk.GetSessionInput{
		SessionArn: arn, PrincipalArn: aws.String(accountStar),
	})
	require.NoError(t, err)
	assert.Equal(t, aws.ToString(arn), aws.ToString(byWildcard.SessionArn))

	tests := []struct {
		name     string
		who      *signinsdk.Client
		input    *signinsdk.GetSessionInput
		wantCode string
	}{
		{name: "unknown", who: c, input: &signinsdk.GetSessionInput{
			SessionArn: aws.String("arn:aws:signin:us-east-1:123456789012:session/nope"),
		}, wantCode: "ResourceNotFoundException"},
		{name: "other principal", who: c, input: &signinsdk.GetSessionInput{
			SessionArn: arn, PrincipalArn: aws.String("arn:aws:iam::" + testAccount + ":role/ops"),
		}, wantCode: "ResourceNotFoundException"},
		{name: "other account", who: f.client(t, otherAcct), input: &signinsdk.GetSessionInput{SessionArn: arn},
			wantCode: "ResourceNotFoundException"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, getErr := tt.who.GetSession(t.Context(), tt.input)
			require.Error(t, getErr)
			assert.Equal(t, tt.wantCode, apiCode(getErr))
		})
	}

	f.clock.advance(13 * time.Hour)

	_, err = c.GetSession(t.Context(), &signinsdk.GetSessionInput{SessionArn: arn})
	require.Error(t, err)
	assert.Equal(t, "ResourceNotFoundException", apiCode(err))
}

func TestGetSessionTracksRefresh(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	c := f.self(t)
	refresh := login(t, f, c)

	arn := listAll(t, c, &signinsdk.ListSessionsInput{})[0].SessionArn
	before, err := c.GetSession(t.Context(), &signinsdk.GetSessionInput{SessionArn: arn})
	require.NoError(t, err)

	f.clock.advance(5 * time.Minute)

	_, err = c.CreateOAuth2Token(t.Context(), tokenInput("refresh_token", func(b *types.CreateOAuth2TokenRequestBody) {
		b.RefreshToken = aws.String(refresh)
	}))
	require.NoError(t, err)

	after, err := c.GetSession(t.Context(), &signinsdk.GetSessionInput{SessionArn: arn})
	require.NoError(t, err)
	assert.Equal(t, aws.ToInt64(before.LastUsedAt)+300, aws.ToInt64(after.LastUsedAt))
	assert.Equal(t, aws.ToInt64(before.IssuedAt), aws.ToInt64(after.IssuedAt))
}

func TestBatchRevokeSessions(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	c := f.self(t)
	refresh := login(t, f, c)
	f.clock.advance(time.Second)
	login(t, f, c)

	items := listAll(t, c, &signinsdk.ListSessionsInput{})
	require.Len(t, items, 2)

	missing := aws.String("arn:aws:signin:us-east-1:123456789012:session/missing")

	out, err := c.BatchRevokeSessions(t.Context(), &signinsdk.BatchRevokeSessionsInput{
		SessionArns: []string{aws.ToString(items[0].SessionArn), aws.ToString(missing)},
		Reason:      aws.String("lost laptop"),
	})
	require.NoError(t, err)
	require.Len(t, out.RevokedSessions, 1)
	assert.Equal(t, aws.ToString(items[0].SessionArn), aws.ToString(out.RevokedSessions[0].SessionArn))
	require.Len(t, out.Errors, 1)
	assert.Equal(t, aws.ToString(missing), aws.ToString(out.Errors[0].SessionArn))
	assert.NotEmpty(t, aws.ToString(out.Errors[0].Code))
	assert.NotEmpty(t, aws.ToString(out.Errors[0].Message))

	again, err := c.BatchRevokeSessions(t.Context(), &signinsdk.BatchRevokeSessionsInput{
		SessionArns: []string{aws.ToString(items[0].SessionArn)},
	})
	require.NoError(t, err)
	assert.Len(t, again.RevokedSessions, 1)
	assert.Empty(t, again.Errors)

	revoked := listAll(t, c, &signinsdk.ListSessionsInput{Status: types.SessionStatusRevoked})
	require.Len(t, revoked, 1)
	assert.Equal(t, aws.ToString(items[0].SessionArn), aws.ToString(revoked[0].SessionArn))

	_, err = c.CreateOAuth2Token(t.Context(), tokenInput("refresh_token", func(b *types.CreateOAuth2TokenRequestBody) {
		b.RefreshToken = aws.String(refresh)
	}))
	require.Error(t, err)
	assert.Equal(t, "AccessDeniedException", apiCode(err))

	foreign, err := f.client(t, otherAcct).BatchRevokeSessions(t.Context(), &signinsdk.BatchRevokeSessionsInput{
		SessionArns: []string{aws.ToString(items[1].SessionArn)},
	})
	require.NoError(t, err)
	assert.Empty(t, foreign.RevokedSessions)
	assert.Len(t, foreign.Errors, 1)
}

func TestBatchRevokeSessionsValidation(t *testing.T) {
	t.Parallel()

	arns := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = "arn:aws:signin:us-east-1:123456789012:session/x"
		}

		return out
	}

	tests := []struct {
		name  string
		input signinsdk.BatchRevokeSessionsInput
	}{
		{name: "none", input: signinsdk.BatchRevokeSessionsInput{SessionArns: arns(0)}},
		{name: "six", input: signinsdk.BatchRevokeSessionsInput{SessionArns: arns(6)}},
		{name: "bad principal", input: signinsdk.BatchRevokeSessionsInput{
			SessionArns: arns(1), PrincipalArn: aws.String("nope"),
		}},
		{name: "foreign principal", input: signinsdk.BatchRevokeSessionsInput{
			SessionArns: arns(1), PrincipalArn: aws.String("arn:aws:iam::" + otherAcct + ":*"),
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			_, err := f.self(t).BatchRevokeSessions(t.Context(), &tt.input)
			require.Error(t, err)
		})
	}
}

func TestBearerTokenSessions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		grant     string
		resource  string
		duration  *int32
		wantCode  string
		wantTTL   int32
		wantError bool
	}{
		{name: "default", grant: "client_credentials", resource: "ecr.amazonaws.com", wantTTL: 43200},
		{
			name:     "custom",
			grant:    "client_credentials",
			resource: "ecr.amazonaws.com",
			duration: aws.Int32(600),
			wantTTL:  600,
		},
		{name: "bad grant", grant: "password", resource: "ecr.amazonaws.com", wantCode: "ValidationException"},
		{name: "bad resource", grant: "client_credentials", resource: "not a service", wantCode: "ValidationException"},
		{name: "too short", grant: "client_credentials", resource: "ecr.amazonaws.com", duration: aws.Int32(299),
			wantCode: "ValidationException"},
		{name: "too long", grant: "client_credentials", resource: "ecr.amazonaws.com", duration: aws.Int32(43201),
			wantCode: "ValidationException"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			c := f.self(t)

			out, err := c.CreateBearerToken(t.Context(), &signinsdk.CreateBearerTokenInput{
				GrantType: aws.String(tt.grant), Resource: aws.String(tt.resource), DurationSeconds: tt.duration,
			})
			if tt.wantCode != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "Bearer", aws.ToString(out.TokenType))
			assert.Equal(t, tt.wantTTL, aws.ToInt32(out.ExpiresIn))

			intro, err := c.IntrospectOAuth2TokenWithIAM(t.Context(), &signinsdk.IntrospectOAuth2TokenWithIAMInput{
				Token: out.AccessToken,
			})
			require.NoError(t, err)
			assert.True(t, aws.ToBool(intro.Active))

			items := listAll(t, c, &signinsdk.ListSessionsInput{})
			require.Len(t, items, 1)
			assert.Equal(t, tt.resource, aws.ToString(items[0].Resource))
			assert.Equal(t, rootArn, aws.ToString(items[0].PrincipalArn))
			assert.Equal(t, aws.ToInt64(items[0].IssuedAt)+int64(tt.wantTTL), aws.ToInt64(items[0].ExpiresAt))

			_, err = c.BatchRevokeSessions(t.Context(), &signinsdk.BatchRevokeSessionsInput{
				SessionArns: []string{aws.ToString(items[0].SessionArn)},
			})
			require.NoError(t, err)

			intro, err = c.IntrospectOAuth2TokenWithIAM(t.Context(), &signinsdk.IntrospectOAuth2TokenWithIAMInput{
				Token: out.AccessToken,
			})
			require.NoError(t, err)
			assert.False(t, aws.ToBool(intro.Active))
		})
	}
}

func bearer(t *testing.T, c *signinsdk.Client, resource string) string {
	t.Helper()

	out, err := c.CreateBearerToken(t.Context(), &signinsdk.CreateBearerTokenInput{
		GrantType: aws.String("client_credentials"), Resource: aws.String(resource),
	})
	require.NoError(t, err)

	return aws.ToString(out.AccessToken)
}

func TestTokenExchange(t *testing.T) {
	t.Parallel()

	const jwtType = "urn:ietf:params:oauth:token-type:jwt"

	policy := "arn:aws:iam::123456789012:policy/Scoped"

	tests := []struct {
		input    func(subject string) *signinsdk.CreateOAuth2TokenWithTokenExchangeInput
		check    func(t *testing.T, out *signinsdk.CreateOAuth2TokenWithTokenExchangeOutput)
		name     string
		wantCode string
	}{
		{
			name: "token exchange",
			input: func(s string) *signinsdk.CreateOAuth2TokenWithTokenExchangeInput {
				return &signinsdk.CreateOAuth2TokenWithTokenExchangeInput{
					GrantType: aws.String(
						"urn:ietf:params:oauth:grant-type:token-exchange",
					),
					SubjectToken:     aws.String(s),
					SubjectTokenType: aws.String(jwtType),
					Resource:         aws.String("glue.amazonaws.com"),
				}
			},
			check: func(t *testing.T, out *signinsdk.CreateOAuth2TokenWithTokenExchangeOutput) {
				t.Helper()
				assert.Equal(t, "urn:ietf:params:oauth:token-type:access_token", aws.ToString(out.IssuedTokenType))
				assert.EqualValues(t, 3600, aws.ToInt32(out.ExpiresIn))
				assert.Nil(t, out.Resource)
			},
		},
		{
			name: "jwt bearer",
			input: func(s string) *signinsdk.CreateOAuth2TokenWithTokenExchangeInput {
				return &signinsdk.CreateOAuth2TokenWithTokenExchangeInput{
					GrantType: aws.String("urn:ietf:params:oauth:grant-type:jwt-bearer"), Assertion: aws.String(s),
					Resource: aws.String("https://aws-mcp.us-east-1.api.aws/mcp"), Scope: aws.String(policy),
				}
			},
			check: func(t *testing.T, out *signinsdk.CreateOAuth2TokenWithTokenExchangeOutput) {
				t.Helper()
				assert.Equal(t, "https://aws-mcp.us-east-1.api.aws/mcp", aws.ToString(out.Resource))
				assert.Equal(t, policy, aws.ToString(out.Scope))
				assert.Nil(t, out.IssuedTokenType)
			},
		},
		{
			name: "unknown grant",
			input: func(string) *signinsdk.CreateOAuth2TokenWithTokenExchangeInput {
				return &signinsdk.CreateOAuth2TokenWithTokenExchangeInput{GrantType: aws.String("password")}
			},
			wantCode: "ValidationException",
		},
		{
			name: "foreign subject token",
			input: func(string) *signinsdk.CreateOAuth2TokenWithTokenExchangeInput {
				return &signinsdk.CreateOAuth2TokenWithTokenExchangeInput{
					GrantType:    aws.String("urn:ietf:params:oauth:grant-type:token-exchange"),
					SubjectToken: aws.String("a.b.c"), SubjectTokenType: aws.String(jwtType),
					Resource: aws.String("glue.amazonaws.com"),
				}
			},
			wantCode: "ValidationException",
		},
		{
			name: "bad subject type",
			input: func(s string) *signinsdk.CreateOAuth2TokenWithTokenExchangeInput {
				return &signinsdk.CreateOAuth2TokenWithTokenExchangeInput{
					GrantType:    aws.String("urn:ietf:params:oauth:grant-type:token-exchange"),
					SubjectToken: aws.String(s), SubjectTokenType: aws.String("urn:ietf:params:oauth:token-type:saml2"),
					Resource: aws.String("glue.amazonaws.com"),
				}
			},
			wantCode: "ValidationException",
		},
		{
			name: "bad target",
			input: func(s string) *signinsdk.CreateOAuth2TokenWithTokenExchangeInput {
				return &signinsdk.CreateOAuth2TokenWithTokenExchangeInput{
					GrantType:    aws.String("urn:ietf:params:oauth:grant-type:token-exchange"),
					SubjectToken: aws.String(s), SubjectTokenType: aws.String(jwtType), Resource: aws.String("glue"),
				}
			},
			wantCode: "ValidationException",
		},
		{
			name: "jwt bearer without resource",
			input: func(s string) *signinsdk.CreateOAuth2TokenWithTokenExchangeInput {
				return &signinsdk.CreateOAuth2TokenWithTokenExchangeInput{
					GrantType: aws.String("urn:ietf:params:oauth:grant-type:jwt-bearer"), Assertion: aws.String(s),
				}
			},
			wantCode: "ValidationException",
		},
		{
			name: "jwt bearer bad scope",
			input: func(s string) *signinsdk.CreateOAuth2TokenWithTokenExchangeInput {
				return &signinsdk.CreateOAuth2TokenWithTokenExchangeInput{
					GrantType: aws.String("urn:ietf:params:oauth:grant-type:jwt-bearer"), Assertion: aws.String(s),
					Resource: aws.String("https://example.com/mcp"), Scope: aws.String("admin"),
				}
			},
			wantCode: "ValidationException",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			c := f.self(t)
			subject := bearer(t, c, "ecr.amazonaws.com")

			out, err := c.CreateOAuth2TokenWithTokenExchange(t.Context(), tt.input(subject))
			if tt.wantCode != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, apiCode(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "Bearer", aws.ToString(out.TokenType))

			intro, err := c.IntrospectOAuth2TokenWithIAM(t.Context(), &signinsdk.IntrospectOAuth2TokenWithIAMInput{
				Token: out.AccessToken,
			})
			require.NoError(t, err)
			assert.True(t, aws.ToBool(intro.Active))
			assert.Equal(t, rootArn, aws.ToString(intro.Sub))

			tt.check(t, out)
			assert.Len(t, listAll(t, c, &signinsdk.ListSessionsInput{}), 2)
		})
	}
}

func TestTokenExchangeSubjectLifetime(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	c := f.self(t)

	short, err := c.CreateBearerToken(t.Context(), &signinsdk.CreateBearerTokenInput{
		GrantType: aws.String("client_credentials"), Resource: aws.String("ecr.amazonaws.com"),
		DurationSeconds: aws.Int32(600),
	})
	require.NoError(t, err)

	in := &signinsdk.CreateOAuth2TokenWithTokenExchangeInput{
		GrantType:    aws.String("urn:ietf:params:oauth:grant-type:token-exchange"),
		SubjectToken: short.AccessToken,
		SubjectTokenType: aws.String(
			"urn:ietf:params:oauth:token-type:jwt",
		),
		Resource: aws.String("glue.amazonaws.com"),
	}

	f.clock.advance(5 * time.Minute)

	out, err := c.CreateOAuth2TokenWithTokenExchange(t.Context(), in)
	require.NoError(t, err)
	assert.EqualValues(t, 300, aws.ToInt32(out.ExpiresIn))

	f.clock.advance(6 * time.Minute)

	_, err = c.CreateOAuth2TokenWithTokenExchange(t.Context(), in)
	require.Error(t, err)
	assert.Equal(t, "ValidationException", apiCode(err))
}

func TestSessionsSnapshotRoundTrip(t *testing.T) {
	t.Parallel()

	src := newFixture(t)
	c := src.self(t)
	login(t, src, c)
	login(t, src, c)

	items := listAll(t, c, &signinsdk.ListSessionsInput{})
	require.Len(t, items, 2)

	_, err := c.BatchRevokeSessions(t.Context(), &signinsdk.BatchRevokeSessionsInput{
		SessionArns: []string{aws.ToString(items[0].SessionArn)},
	})
	require.NoError(t, err)

	snap := src.backend.Snapshot(t.Context())

	dst := newFixtureWith(t, signin.NewInMemoryBackend(testAccount, testRegion))
	require.NoError(t, dst.backend.Restore(t.Context(), snap))

	restored := listAll(t, dst.self(t), &signinsdk.ListSessionsInput{})
	require.Len(t, restored, 2)

	got, err := dst.self(t).GetSession(t.Context(), &signinsdk.GetSessionInput{SessionArn: items[0].SessionArn})
	require.NoError(t, err)
	assert.Equal(t, types.SessionStatusRevoked, got.Status)
	assert.NotEmpty(t, aws.ToString(got.UserAgent))
}
