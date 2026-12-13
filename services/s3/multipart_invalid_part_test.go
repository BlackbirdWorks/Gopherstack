package s3_test

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/logger"
	"github.com/blackbirdworks/gopherstack/services/s3"
)

type partsFixture struct {
	handler  *s3.S3Handler
	backend  *s3.InMemoryBackend
	etags    map[int]string
	uploadID string
}

func newPartsFixture(t *testing.T, parts ...int) *partsFixture {
	t.Helper()

	handler, backend := newTestHandler(t)
	require.Equal(t, http.StatusOK, doRequest(handler, http.MethodPut, "/mpu-bkt", nil, nil).Code)

	rec := doRequest(handler, http.MethodPost, "/mpu-bkt/obj?uploads", nil, nil)
	require.Equal(t, http.StatusOK, rec.Code)

	var created struct {
		UploadID string `xml:"UploadId"`
	}
	require.NoError(t, xml.Unmarshal(rec.Body.Bytes(), &created))

	f := &partsFixture{handler: handler, backend: backend, uploadID: created.UploadID, etags: map[int]string{}}
	for _, n := range parts {
		f.upload(t, n, fmt.Sprintf("payload-%d", n))
	}

	return f
}

func (f *partsFixture) upload(t *testing.T, n int, body string) {
	t.Helper()

	rec := doRequest(f.handler, http.MethodPut,
		fmt.Sprintf("/mpu-bkt/obj?partNumber=%d&uploadId=%s", n, f.uploadID), strings.NewReader(body), nil)
	require.Equal(t, http.StatusOK, rec.Code)
	f.etags[n] = rec.Header().Get("ETag")
}

func completeXML(parts [][3]string) string {
	var sb strings.Builder

	sb.WriteString("<CompleteMultipartUpload>")

	for _, p := range parts {
		fmt.Fprintf(&sb, "<Part><ETag>%s</ETag><PartNumber>%s</PartNumber>%s</Part>", p[0], p[1], p[2])
	}

	sb.WriteString("</CompleteMultipartUpload>")

	return sb.String()
}

func (f *partsFixture) complete(t *testing.T, body string) (*httptest.ResponseRecorder, string) {
	t.Helper()

	var buf bytes.Buffer

	ctx := logger.Save(t.Context(), slog.New(slog.NewTextHandler(&buf, nil)))
	req := httptest.NewRequest(http.MethodPost, "/mpu-bkt/obj?uploadId="+f.uploadID, strings.NewReader(body)).
		WithContext(ctx)
	rec := httptest.NewRecorder()
	_ = f.handler.Handler()(echo.New().NewContext(req, rec))

	return rec, buf.String()
}

func TestCompleteMultipartUpload_InvalidPartDiagnostics(t *testing.T) {
	t.Parallel()

	tests := []struct {
		prepare    func(f *partsFixture)
		parts      func(f *partsFixture) [][3]string
		name       string
		wantReason string
		wantFields []string
	}{
		{
			name: "missing",
			parts: func(f *partsFixture) [][3]string {
				return [][3]string{{f.etags[1], "1", ""}, {"abc", "3", ""}}
			},
			wantReason: "missing",
			wantFields: []string{"part_number=3", "sent_etag=abc", `stored_parts="[1 2]"`},
		},
		{
			name: "etag mismatch",
			parts: func(_ *partsFixture) [][3]string {
				return [][3]string{{strings.Repeat("0", 32), "2", ""}}
			},
			wantReason: "etag_mismatch",
			wantFields: []string{"part_number=2", "sent_etag=" + strings.Repeat("0", 32), `stored_parts="[1 2]"`},
		},
		{
			name: "undecodable stored etag",
			prepare: func(f *partsFixture) {
				f.backend.SetStoredPartETag("mpu-bkt", f.uploadID, 1, `"zz"`)
			},
			parts: func(*partsFixture) [][3]string {
				return [][3]string{{`"zz"`, "1", ""}}
			},
			wantReason: "undecodable_stored_etag",
			wantFields: []string{"part_number=1", "stored_etag=\"\\\"zz\\\"\""},
		},
		{
			name: "out of range",
			parts: func(f *partsFixture) [][3]string {
				return [][3]string{{f.etags[1], "0", ""}}
			},
			wantReason: "out_of_range",
			wantFields: []string{"part_number=0"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newPartsFixture(t, 1, 2)
			if tt.prepare != nil {
				tt.prepare(f)
			}

			rec, logs := f.complete(t, completeXML(tt.parts(f)))
			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Contains(t, rec.Body.String(), "InvalidPart")
			assert.Contains(t, logs, "level=WARN")
			assert.Contains(t, logs, "reason="+tt.wantReason)
			assert.Contains(t, logs, "bucket=mpu-bkt")
			assert.Contains(t, logs, "key=obj")
			assert.Contains(t, logs, "upload_id="+f.uploadID)

			for _, want := range tt.wantFields {
				assert.Contains(t, logs, want)
			}
		})
	}
}

func TestCompleteMultipartUpload_ClientVariants(t *testing.T) {
	t.Parallel()

	unquote := func(s string) string { return strings.Trim(s, `"`) }

	tests := []struct {
		reupload func(t *testing.T, f *partsFixture)
		parts    func(f *partsFixture) [][3]string
		name     string
		wantErr  string
		wantCode int
	}{
		{
			name: "quoted etags",
			parts: func(f *partsFixture) [][3]string {
				return [][3]string{{f.etags[1], "1", ""}, {f.etags[2], "2", ""}}
			},
			wantCode: http.StatusOK,
		},
		{
			name: "unquoted etags",
			parts: func(f *partsFixture) [][3]string {
				return [][3]string{{unquote(f.etags[1]), "1", ""}, {unquote(f.etags[2]), "2", ""}}
			},
			wantCode: http.StatusOK,
		},
		{
			name: "per part checksum fields",
			parts: func(f *partsFixture) [][3]string {
				return [][3]string{
					{
						f.etags[1],
						"1",
						"<ChecksumCRC32>AAAAAA==</ChecksumCRC32><ChecksumCRC64NVME>AAAAAAAAAAA=</ChecksumCRC64NVME>",
					},
					{f.etags[2], "2", "<ChecksumSHA256>AAAA</ChecksumSHA256>"},
				}
			},
			wantCode: http.StatusOK,
		},
		{
			name: "out of order",
			parts: func(f *partsFixture) [][3]string {
				return [][3]string{{f.etags[2], "2", ""}, {f.etags[1], "1", ""}}
			},
			wantCode: http.StatusBadRequest,
			wantErr:  "InvalidPartOrder",
		},
		{
			name: "duplicate part numbers",
			parts: func(f *partsFixture) [][3]string {
				return [][3]string{{f.etags[1], "1", ""}, {f.etags[1], "1", ""}}
			},
			wantCode: http.StatusBadRequest,
			wantErr:  "InvalidPartOrder",
		},
		{
			name: "reupload same bytes",
			reupload: func(t *testing.T, f *partsFixture) {
				t.Helper()
				f.upload(t, 1, "payload-1")
			},
			parts: func(f *partsFixture) [][3]string {
				return [][3]string{{f.etags[1], "1", ""}, {f.etags[2], "2", ""}}
			},
			wantCode: http.StatusOK,
		},
		{
			name: "reupload new bytes stale etag",
			reupload: func(t *testing.T, f *partsFixture) {
				t.Helper()
				stale := f.etags[1]
				f.upload(t, 1, "different-bytes")
				f.etags[3] = stale
			},
			parts: func(f *partsFixture) [][3]string {
				return [][3]string{{f.etags[3], "1", ""}, {f.etags[2], "2", ""}}
			},
			wantCode: http.StatusBadRequest,
			wantErr:  "InvalidPart",
		},
		{
			name: "reupload new bytes fresh etag",
			reupload: func(t *testing.T, f *partsFixture) {
				t.Helper()
				f.upload(t, 1, "different-bytes")
			},
			parts: func(f *partsFixture) [][3]string {
				return [][3]string{{f.etags[1], "1", ""}, {f.etags[2], "2", ""}}
			},
			wantCode: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newPartsFixture(t, 1, 2)
			if tt.reupload != nil {
				tt.reupload(t, f)
			}

			rec, _ := f.complete(t, completeXML(tt.parts(f)))
			assert.Equal(t, tt.wantCode, rec.Code, rec.Body.String())

			if tt.wantErr != "" {
				assert.Contains(t, rec.Body.String(), "<Code>"+tt.wantErr+"</Code>")
			}
		})
	}
}
