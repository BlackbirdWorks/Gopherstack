package glue_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
	"github.com/blackbirdworks/gopherstack/services/glue"
)

// dispatchNewOp sends an operation and expects HTTP 200.
func dispatchNewOp(t *testing.T, h *glue.Handler, op string, body any) map[string]any {
	t.Helper()
	rr := doGlueOp(t, h, op, body)
	if rr.Code != http.StatusOK {
		t.Fatalf("op %s: got status %d, body: %s", op, rr.Code, rr.Body.String())
	}
	var out map[string]any
	if err := json.UnmarshalDecode(jsontext.NewDecoder(rr.Body), &out, jsonx.V1()); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	return out
}

func newGlueHandler(t *testing.T) *glue.Handler {
	t.Helper()
	b := glue.NewInMemoryBackend("123456789012", "us-east-1")

	return glue.NewHandler(b)
}

// TestCatalog tests Catalog CRUD.
func TestCatalog(t *testing.T) {
	t.Parallel()
	h := newGlueHandler(t)

	// CreateCatalog. The real CreateCatalogInput has no CatalogId member at
	// all (api_op_CreateCatalog.go) -- a catalog is created and addressed
	// purely by Name.
	dispatchNewOp(t, h, "CreateCatalog", map[string]any{
		"Name": "my-catalog",
		"CatalogInput": map[string]any{
			"Description": "test catalog",
		},
	})

	// GetCatalog
	out := dispatchNewOp(t, h, "GetCatalog", map[string]any{"CatalogId": "my-catalog"})
	catalog := out["Catalog"].(map[string]any)
	if catalog["CatalogId"] != "my-catalog" {
		t.Errorf("CatalogId mismatch: %v", catalog)
	}
	if catalog["Name"] != "my-catalog" {
		t.Errorf("Name mismatch: %v", catalog)
	}

	// GetCatalogs
	out2 := dispatchNewOp(t, h, "GetCatalogs", map[string]any{})
	catalogs, _ := out2["CatalogList"].([]any)
	if len(catalogs) != 1 {
		t.Errorf("expected 1 catalog, got %d", len(catalogs))
	}

	// UpdateCatalog
	dispatchNewOp(t, h, "UpdateCatalog", map[string]any{
		"CatalogId": "my-catalog",
		"CatalogInput": map[string]any{
			"Description": "updated catalog",
		},
	})

	// DeleteCatalog
	dispatchNewOp(t, h, "DeleteCatalog", map[string]any{"CatalogId": "my-catalog"})

	// Verify deletion
	dispatchNewOpExpectError(t, h, "GetCatalog", map[string]any{"CatalogId": "my-catalog"})
}

// TestDataCatalogEncryptionSettings tests encryption settings.
func TestDataCatalogEncryptionSettings(t *testing.T) {
	t.Parallel()
	h := newGlueHandler(t)

	// PutDataCatalogEncryptionSettings
	dispatchNewOp(t, h, "PutDataCatalogEncryptionSettings", map[string]any{
		"DataCatalogEncryptionSettings": map[string]any{
			"EncryptionAtRest": map[string]any{
				"CatalogEncryptionMode": "SSE-KMS",
				"SseAwsKmsKeyId":        "key-id",
			},
		},
	})

	// GetDataCatalogEncryptionSettings
	out := dispatchNewOp(t, h, "GetDataCatalogEncryptionSettings", map[string]any{})
	settings := out["DataCatalogEncryptionSettings"].(map[string]any)
	ear, _ := settings["EncryptionAtRest"].(map[string]any)
	if ear == nil || ear["CatalogEncryptionMode"] != "SSE-KMS" {
		t.Errorf("EncryptionAtRest mismatch: %v", settings)
	}
}

func TestDataCatalogExportConfiguration(t *testing.T) {
	t.Parallel()

	enc := map[string]any{"EncryptionConfiguration": map[string]any{
		"SseAlgorithm": "aws:kms", "KmsKeyArn": "arn:aws:kms:us-east-1:123456789012:key/test-key",
	}}

	tests := []struct {
		check func(t *testing.T, got map[string]any)
		want  map[string]string
		name  string
		puts  []map[string]any
		code  int
	}{
		{
			name: "default",
			want: map[string]string{"Assets": "DISABLED", "DataQuality": "DISABLED", "Lineage": "DISABLED"},
			code: http.StatusOK,
			check: func(t *testing.T, got map[string]any) {
				t.Helper()
				assert.Nil(t, got["CreatedAt"])
				assert.Nil(t, got["S3TablesConfiguration"])
			},
		},
		{
			name: "enable assets with encryption",
			puts: []map[string]any{{
				"Assets": map[string]any{"S3TablesExport": "ENABLED"}, "S3TablesConfiguration": enc,
			}},
			want: map[string]string{"Assets": "ENABLED", "DataQuality": "DISABLED", "Lineage": "DISABLED"},
			code: http.StatusOK,
			check: func(t *testing.T, got map[string]any) {
				t.Helper()
				assert.NotNil(t, got["CreatedAt"])
				assert.NotNil(t, got["UpdatedAt"])
				cfg, _ := got["S3TablesConfiguration"].(map[string]any)
				require.NotNil(t, cfg)
				encCfg, _ := cfg["EncryptionConfiguration"].(map[string]any)
				assert.Equal(t, "aws:kms", encCfg["SseAlgorithm"])
				assert.Nil(t, cfg["TableBucketArn"])
			},
		},
		{
			name: "categories merge",
			puts: []map[string]any{
				{"Assets": map[string]any{"S3TablesExport": "ENABLED"}},
				{"Lineage": map[string]any{"S3TablesExport": "ENABLED"}},
				{"Assets": map[string]any{"S3TablesExport": "DISABLED"}},
			},
			want: map[string]string{"Assets": "DISABLED", "DataQuality": "DISABLED", "Lineage": "ENABLED"},
			code: http.StatusOK,
		},
		{
			name: "invalid setting",
			puts: []map[string]any{{"DataQuality": map[string]any{"S3TablesExport": "MAYBE"}}},
			code: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newGlueHandler(t)

			for _, p := range tt.puts {
				rr := doGlueOp(t, h, "PutDataCatalogExportConfiguration", p)
				if tt.code != http.StatusOK {
					assert.Equal(t, tt.code, rr.Code)
					assert.Contains(t, rr.Body.String(), "InvalidInputException")

					return
				}

				require.Equal(t, http.StatusOK, rr.Code)
			}

			got := dispatchNewOp(t, h, "GetDataCatalogExportConfiguration", map[string]any{})

			for category, setting := range tt.want {
				res, _ := got[category].(map[string]any)
				require.NotNil(t, res, category)
				assert.Equal(t, setting, res["S3TablesExport"], category)

				state, _ := res["S3TablesExportState"].(map[string]any)
				assert.Equal(t, setting, state["Status"], category)
			}

			if tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}

// TestCatalogImport_Lifecycle verifies that ImportCatalogToGlue sets the
// import state and GetCatalogImportStatus reflects it.
func TestCatalogImport_Lifecycle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		catalogID     string
		importFirst   bool
		wantCompleted bool
	}{
		{
			name:          "not_yet_imported_returns_false",
			catalogID:     "my-catalog",
			importFirst:   false,
			wantCompleted: false,
		},
		{
			name:          "after_import_returns_completed",
			catalogID:     "my-catalog",
			importFirst:   true,
			wantCompleted: true,
		},
		{
			name:          "empty_catalog_id_uses_account_default",
			catalogID:     "",
			importFirst:   true,
			wantCompleted: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t)

			if tc.importFirst {
				rec := doGlueRequest(t, h, "ImportCatalogToGlue", map[string]any{
					"CatalogId": tc.catalogID,
				})
				require.Equal(t, http.StatusOK, rec.Code)
			}

			getRec := doGlueRequest(t, h, "GetCatalogImportStatus", map[string]any{
				"CatalogId": tc.catalogID,
			})
			require.Equal(t, http.StatusOK, getRec.Code)

			var out struct {
				ImportStatus struct {
					ImportedBy      string  `json:"ImportedBy"`
					ImportTime      float64 `json:"ImportTime"`
					ImportCompleted bool    `json:"ImportCompleted"`
				} `json:"ImportStatus"`
			}
			require.NoError(t, json.Unmarshal(getRec.Body.Bytes(), &out, jsonx.V1()))
			assert.Equal(t, tc.wantCompleted, out.ImportStatus.ImportCompleted)

			if tc.wantCompleted {
				assert.NotEmpty(t, out.ImportStatus.ImportedBy)
				assert.Greater(t, out.ImportStatus.ImportTime, float64(0))
			}
		})
	}
}

// TestCatalogImport_Idempotent verifies repeated imports overwrite state.
func TestCatalogImport_Idempotent(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t)
	for range 3 {
		rec := doGlueRequest(t, h, "ImportCatalogToGlue", map[string]any{"CatalogId": "c1"})
		require.Equal(t, http.StatusOK, rec.Code)
	}

	getRec := doGlueRequest(t, h, "GetCatalogImportStatus", map[string]any{"CatalogId": "c1"})
	require.Equal(t, http.StatusOK, getRec.Code)

	var out struct {
		ImportStatus struct {
			ImportCompleted bool `json:"ImportCompleted"`
		} `json:"ImportStatus"`
	}
	require.NoError(t, json.Unmarshal(getRec.Body.Bytes(), &out, jsonx.V1()))
	assert.True(t, out.ImportStatus.ImportCompleted)
}

// TestCatalogImportStatus tests GetCatalogImportStatus and ImportCatalogToGlue.
func TestCatalogImportStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		catalogID     string
		importFirst   bool
		wantCompleted bool
	}{
		{
			name:          "default_not_imported",
			importFirst:   false,
			catalogID:     "account-level",
			wantCompleted: false,
		},
		{
			name:          "after_import_completed",
			importFirst:   true,
			catalogID:     "account-level",
			wantCompleted: true,
		},
		{
			name:          "empty_catalog_id_defaults",
			importFirst:   false,
			catalogID:     "",
			wantCompleted: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t)

			if tc.importFirst {
				importRec := doGlueRequest(t, h, "ImportCatalogToGlue", map[string]any{
					"CatalogId": tc.catalogID,
				})
				require.Equal(t, http.StatusOK, importRec.Code)
			}

			input := map[string]any{}
			if tc.catalogID != "" {
				input["CatalogId"] = tc.catalogID
			}

			rec := doGlueRequest(t, h, "GetCatalogImportStatus", input)
			require.Equal(t, http.StatusOK, rec.Code)

			var out struct {
				ImportStatus struct {
					ImportedBy      string  `json:"ImportedBy"`
					ImportTime      float64 `json:"ImportTime"`
					ImportCompleted bool    `json:"ImportCompleted"`
				} `json:"ImportStatus"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out, jsonx.V1()))
			assert.Equal(t, tc.wantCompleted, out.ImportStatus.ImportCompleted)

			if tc.wantCompleted {
				assert.NotZero(t, out.ImportStatus.ImportTime)
				assert.Equal(t, "Glue", out.ImportStatus.ImportedBy)
			}
		})
	}
}
