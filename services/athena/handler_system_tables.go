package athena

import (
	"encoding/json/v2"

	"github.com/blackbirdworks/gopherstack/pkgs/jsonx"
)

type createSystemTableInput struct {
	TableName          string `json:"TableName"`
	ClientRequestToken string `json:"ClientRequestToken"`
	KmsKeyArn          string `json:"KmsKeyArn"`
	Tags               []Tag  `json:"Tags"`
}

type updateSystemTableInput struct {
	TableName string `json:"TableName"`
	KmsKeyArn string `json:"KmsKeyArn"`
}

type systemTableNameInput struct {
	TableName string `json:"TableName"`
}

func systemTableConfigWire(c *SystemTableConfiguration) map[string]any {
	out := map[string]any{
		"TableName":      c.TableName,
		"CreatedAt":      c.CreatedAt,
		"LastModifiedAt": c.LastModifiedAt,
	}
	if c.KmsKeyArn != "" {
		out["KmsKeyArn"] = c.KmsKeyArn
	}

	return out
}

func (h *Handler) systemTableOps() map[string]athenaActionFn {
	return map[string]athenaActionFn{
		"CreateSystemTableConfiguration": func(b []byte) (any, error) {
			var in createSystemTableInput
			if err := json.Unmarshal(b, &in, jsonx.V1()); err != nil {
				return nil, err
			}

			if _, err := h.replayCreate(
				"CreateSystemTableConfiguration", in.ClientRequestToken, in,
				func(id string) error {
					_, err := h.Backend.GetSystemTableConfiguration(id)

					return err
				},
				func() (string, error) {
					_, err := h.Backend.CreateSystemTableConfiguration(
						in.TableName,
						in.KmsKeyArn,
						tagsFromSlice(in.Tags),
					)

					return in.TableName, err
				},
			); err != nil {
				return nil, err
			}

			cfg, err := h.Backend.GetSystemTableConfiguration(in.TableName)
			if err != nil {
				return nil, err
			}

			return systemTableConfigWire(cfg), nil
		},
		"GetSystemTableConfiguration": func(b []byte) (any, error) {
			var in systemTableNameInput
			if err := json.Unmarshal(b, &in, jsonx.V1()); err != nil {
				return nil, err
			}

			cfg, err := h.Backend.GetSystemTableConfiguration(in.TableName)
			if err != nil {
				return nil, err
			}

			return systemTableConfigWire(cfg), nil
		},
		"UpdateSystemTableConfiguration": func(b []byte) (any, error) {
			var in updateSystemTableInput
			if err := json.Unmarshal(b, &in, jsonx.V1()); err != nil {
				return nil, err
			}

			cfg, err := h.Backend.UpdateSystemTableConfiguration(in.TableName, in.KmsKeyArn)
			if err != nil {
				return nil, err
			}

			return systemTableConfigWire(cfg), nil
		},
		"DeleteSystemTableConfiguration": func(b []byte) (any, error) {
			var in systemTableNameInput
			if err := json.Unmarshal(b, &in, jsonx.V1()); err != nil {
				return nil, err
			}

			return struct{}{}, h.Backend.DeleteSystemTableConfiguration(in.TableName)
		},
		"ListSystemTableStatuses": func(b []byte) (any, error) {
			var in listPageInput
			if err := json.Unmarshal(b, &in, jsonx.V1()); err != nil {
				return nil, err
			}

			page, next, err := pageByKey(
				h.tokens, h.Backend.ListSystemTableStatuses(),
				func(s SystemTableStatus) string { return s.TableName }, in.MaxResults, in.NextToken,
			)
			if err != nil {
				return nil, err
			}

			return withNextToken(map[string]any{"Items": page}, next), nil
		},
	}
}
