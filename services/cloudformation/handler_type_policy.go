package cloudformation

import (
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

func (h *Handler) dispatchTypePolicyAndAliasOps(action string, form url.Values, c *echo.Context) (bool, error) {
	switch action {
	case "PutTypePolicy":
		return true, h.handlePutTypePolicy(form, c)
	case "GetTypePolicy":
		return true, h.handleGetTypePolicy(form, c)
	case "DeleteTypePolicy":
		return true, h.handleDeleteTypePolicy(form, c)
	case "SetAlias":
		return true, h.handleSetAlias(form, c)
	case "RemoveAlias":
		return true, h.handleRemoveAlias(form, c)
	}

	return false, nil
}

func (h *Handler) typePolicyError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, ErrTypeNotFound):
		return h.xmlError(c, "TypeNotFoundException", err.Error())
	case errors.Is(err, ErrTypePolicyNotFound):
		return h.xmlErrorStatus(c, http.StatusNotFound, "TypePolicyNotFoundException", err.Error())
	default:
		return h.xmlError(c, "ValidationError", err.Error())
	}
}

func typePolicyArgs(form url.Values) (string, string, bool) {
	kind, name := form.Get("Type"), form.Get("TypeName")

	return kind, name, kind != "" && name != ""
}

func (h *Handler) handlePutTypePolicy(form url.Values, c *echo.Context) error {
	kind, name, ok := typePolicyArgs(form)
	doc := form.Get("PolicyDocument")

	if !ok || doc == "" {
		return h.xmlError(c, "ValidationError", "Type, TypeName and PolicyDocument are required")
	}

	if err := h.Backend.PutTypePolicy(kind, name, doc); err != nil {
		return h.typePolicyError(c, err)
	}

	type response struct {
		XMLName   xml.Name `xml:"PutTypePolicyResponse"`
		Xmlns     string   `xml:"xmlns,attr"`
		Result    struct{} `xml:"PutTypePolicyResult"`
		RequestID string   `xml:"ResponseMetadata>RequestId"`
	}

	return writeXML(c, response{Xmlns: cfnNS, RequestID: uuid.New().String()})
}

func (h *Handler) handleGetTypePolicy(form url.Values, c *echo.Context) error {
	kind, name, ok := typePolicyArgs(form)
	if !ok {
		return h.xmlError(c, "ValidationError", "Type and TypeName are required")
	}

	policy, owner, err := h.Backend.GetTypePolicy(kind, name)
	if err != nil {
		return h.typePolicyError(c, err)
	}

	type result struct {
		OwnerAccountID string `xml:"OwnerAccountId"`
		PolicyDocument string `xml:"PolicyDocument"`
		UpdatedAt      string `xml:"UpdatedAt"`
	}
	type response struct {
		XMLName   xml.Name `xml:"GetTypePolicyResponse"`
		Xmlns     string   `xml:"xmlns,attr"`
		RequestID string   `xml:"ResponseMetadata>RequestId"`
		Result    result   `xml:"GetTypePolicyResult"`
	}

	return writeXML(c, response{
		Xmlns:     cfnNS,
		RequestID: uuid.New().String(),
		Result:    result{OwnerAccountID: owner, PolicyDocument: policy.PolicyDocument, UpdatedAt: policy.UpdatedAt},
	})
}

func (h *Handler) handleDeleteTypePolicy(form url.Values, c *echo.Context) error {
	kind, name, ok := typePolicyArgs(form)
	if !ok {
		return h.xmlError(c, "ValidationError", "Type and TypeName are required")
	}

	if err := h.Backend.DeleteTypePolicy(kind, name); err != nil {
		return h.typePolicyError(c, err)
	}

	type response struct {
		XMLName   xml.Name `xml:"DeleteTypePolicyResponse"`
		Xmlns     string   `xml:"xmlns,attr"`
		Result    struct{} `xml:"DeleteTypePolicyResult"`
		RequestID string   `xml:"ResponseMetadata>RequestId"`
	}

	return writeXML(c, response{Xmlns: cfnNS, RequestID: uuid.New().String()})
}

func (h *Handler) handleSetAlias(form url.Values, c *echo.Context) error {
	alias, stack := form.Get("AliasName"), form.Get("StackName")
	if alias == "" || stack == "" {
		return h.xmlError(c, "ValidationError", "AliasName and StackName are required")
	}

	if err := h.Backend.SetAlias(alias, stack); err != nil {
		if errors.Is(err, ErrAliasExists) {
			return h.xmlError(c, "AlreadyExistsException", err.Error())
		}

		return h.xmlError(c, "ValidationError", err.Error())
	}

	type response struct {
		XMLName   xml.Name `xml:"SetAliasResponse"`
		Xmlns     string   `xml:"xmlns,attr"`
		Result    struct{} `xml:"SetAliasResult"`
		RequestID string   `xml:"ResponseMetadata>RequestId"`
	}

	return writeXML(c, response{Xmlns: cfnNS, RequestID: uuid.New().String()})
}

func (h *Handler) handleRemoveAlias(form url.Values, c *echo.Context) error {
	alias := form.Get("AliasName")
	if alias == "" {
		return h.xmlError(c, "ValidationError", "AliasName is required")
	}

	if err := h.Backend.RemoveAlias(alias); err != nil {
		return h.xmlError(c, "ValidationError", err.Error())
	}

	type response struct {
		XMLName   xml.Name `xml:"RemoveAliasResponse"`
		Xmlns     string   `xml:"xmlns,attr"`
		Result    struct{} `xml:"RemoveAliasResult"`
		RequestID string   `xml:"ResponseMetadata>RequestId"`
	}

	return writeXML(c, response{Xmlns: cfnNS, RequestID: uuid.New().String()})
}
