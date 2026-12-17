package bedrock

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
)

const (
	segTrustedAccessPrograms = "trusted-access-programs"
	segAccountEnrollment     = "account-enrollment"
	segOrgEnrollment         = "organization-enrollment"
	segProjectEnrollment     = "project-enrollment"
	segAccountApplication    = "account-application"
	segOrgApplication        = "organization-application"
	segProjectApplication    = "project-application"

	opGetTrustedAccessProgram   = "GetTrustedAccessProgram"
	opListTrustedAccessPrograms = "ListTrustedAccessPrograms"

	trustedAccessProgramsPath = "/" + segTrustedAccessPrograms

	taSegsProgram       = 2
	taSegsSuffixed      = 3
	taSegsProjectScoped = 4
)

type trustedAccessRoute struct {
	op         string
	programID  string
	scope      string
	identifier string
}

var trustedAccessSuffixOps = map[string]map[string]string{ //nolint:gochecknoglobals // static route table
	segAccountEnrollment: {
		http.MethodGet: "GetTrustedAccessProgramAccountEnrollment",
		http.MethodPut: "PutTrustedAccessProgramAccountEnrollment",
	},
	segOrgEnrollment: {
		http.MethodGet: "GetTrustedAccessProgramOrganizationEnrollment",
		http.MethodPut: "PutTrustedAccessProgramOrganizationEnrollment",
	},
	segProjectEnrollment: {
		http.MethodGet: "GetTrustedAccessProgramProjectEnrollment",
		http.MethodPut: "PutTrustedAccessProgramProjectEnrollment",
	},
	segAccountApplication: {http.MethodPost: "StartTrustedAccessProgramAccountApplication"},
	segOrgApplication:     {http.MethodPost: "StartTrustedAccessProgramOrganizationApplication"},
	segProjectApplication: {http.MethodPost: "StartTrustedAccessProgramProjectApplication"},
}

var trustedAccessSuffixScopes = map[string]string{ //nolint:gochecknoglobals // static route table
	segAccountEnrollment:  taScopeAccount,
	segAccountApplication: taScopeAccount,
	segOrgEnrollment:      taScopeOrganization,
	segOrgApplication:     taScopeOrganization,
	segProjectEnrollment:  taScopeProject,
	segProjectApplication: taScopeProject,
}

func matchTrustedAccessRoute(segs []string, method string) (trustedAccessRoute, bool) {
	if len(segs) == 0 || segs[0] != segTrustedAccessPrograms {
		return trustedAccessRoute{}, false
	}

	switch {
	case len(segs) == 1 && method == http.MethodGet:
		return trustedAccessRoute{op: opListTrustedAccessPrograms}, true
	case len(segs) == taSegsProgram && method == http.MethodGet:
		return trustedAccessRoute{op: opGetTrustedAccessProgram, programID: segs[1]}, true
	case len(segs) < taSegsSuffixed:
		return trustedAccessRoute{}, false
	}

	scope := trustedAccessSuffixScopes[segs[2]]
	op, ok := trustedAccessSuffixOps[segs[2]][method]

	if !ok || (scope == taScopeProject) != (len(segs) == taSegsProjectScoped) || len(segs) > taSegsProjectScoped {
		return trustedAccessRoute{}, false
	}

	rt := trustedAccessRoute{op: op, programID: segs[1], scope: scope}
	if len(segs) == taSegsProjectScoped {
		rt.identifier = segs[3]
	}

	return rt, true
}

func extractTrustedAccessOperation(r *http.Request) (string, bool) {
	rt, ok := matchTrustedAccessRoute(pathSegments(r), r.Method)

	return rt.op, ok
}

func (h *Handler) routeTrustedAccessPrograms(c *echo.Context, body []byte) (bool, error) {
	r := c.Request()

	rt, ok := matchTrustedAccessRoute(pathSegments(r), r.Method)
	if !ok {
		return false, nil
	}

	switch rt.op {
	case opListTrustedAccessPrograms:
		return true, h.handleListTrustedAccessPrograms(c)
	case opGetTrustedAccessProgram:
		return true, h.handleGetTrustedAccessProgram(c, rt)
	}

	switch r.Method {
	case http.MethodGet:
		return true, h.handleGetTrustedAccessEnrollment(c, rt)
	case http.MethodPut:
		return true, h.handlePutTrustedAccessEnrollment(c, rt, body)
	default:
		return true, h.handleStartTrustedAccessApplication(c, rt)
	}
}

type trustedAccessResolvedForWire struct {
	AccountID  string `json:"accountId"`
	ProjectArn string `json:"projectArn,omitempty"`
}

type trustedAccessProgramWire struct {
	UpdatedAt        string                       `json:"updatedAt,omitempty"`
	ProgramID        string                       `json:"programId"`
	Name             string                       `json:"name"`
	Description      string                       `json:"description"`
	ProviderName     string                       `json:"providerName"`
	DetailsURL       string                       `json:"detailsUrl"`
	EnrollmentURL    string                       `json:"enrollmentUrl,omitempty"`
	Status           string                       `json:"status"`
	StatusReason     string                       `json:"statusReason,omitempty"`
	Source           string                       `json:"source"`
	EligibilityScope string                       `json:"eligibilityScope,omitempty"`
	OptIn            string                       `json:"optIn"`
	ResolvedFor      trustedAccessResolvedForWire `json:"resolvedFor"`
}

func trustedAccessProgramToWire(v *TrustedAccessProgramView) trustedAccessProgramWire {
	w := trustedAccessProgramWire{
		ProgramID: v.ProgramID, Name: v.Name, Description: v.Description, ProviderName: v.ProviderName,
		DetailsURL: v.DetailsURL, EnrollmentURL: v.EnrollmentURL, Status: v.Status, StatusReason: v.StatusReason,
		Source: v.Source, EligibilityScope: v.EligibilityScope, OptIn: v.OptIn,
		ResolvedFor: trustedAccessResolvedForWire{AccountID: v.AccountID, ProjectArn: v.ProjectArn},
	}
	if v.UpdatedAt != nil {
		w.UpdatedAt = v.UpdatedAt.Format(time.RFC3339)
	}

	return w
}

func (h *Handler) handleListTrustedAccessPrograms(c *echo.Context) error {
	list, err := h.Backend.ListTrustedAccessPrograms(c.Request().URL.Query().Get("projectIdentifier"))
	if err != nil {
		return h.writeError(c, err)
	}

	out := make([]trustedAccessProgramWire, 0, len(list))
	for _, v := range list {
		out = append(out, trustedAccessProgramToWire(v))
	}

	return c.JSON(http.StatusOK, map[string]any{"programSummaries": out})
}

func (h *Handler) handleGetTrustedAccessProgram(c *echo.Context, rt trustedAccessRoute) error {
	v, err := h.Backend.GetTrustedAccessProgram(rt.programID, c.Request().URL.Query().Get("projectIdentifier"))
	if err != nil {
		return h.writeError(c, err)
	}

	return c.JSON(http.StatusOK, trustedAccessProgramToWire(v))
}

type trustedAccessEnrollmentWire struct {
	UpdatedAt string `json:"updatedAt,omitempty"`
	OptIn     string `json:"optIn"`
}

func trustedAccessEnrollmentToWire(v *TrustedAccessEnrollmentView) trustedAccessEnrollmentWire {
	w := trustedAccessEnrollmentWire{OptIn: v.OptIn}
	if v.UpdatedAt != nil {
		w.UpdatedAt = v.UpdatedAt.Format(time.RFC3339)
	}

	return w
}

func (h *Handler) handleGetTrustedAccessEnrollment(c *echo.Context, rt trustedAccessRoute) error {
	v, err := h.Backend.GetTrustedAccessEnrollment(rt.programID, rt.scope, rt.identifier)
	if err != nil {
		return h.writeError(c, err)
	}

	return c.JSON(http.StatusOK, trustedAccessEnrollmentToWire(v))
}

type putTrustedAccessEnrollmentInput struct {
	OptIn string `json:"optIn"`
}

func (h *Handler) handlePutTrustedAccessEnrollment(c *echo.Context, rt trustedAccessRoute, body []byte) error {
	in, err := parseBody[putTrustedAccessEnrollmentInput](body)
	if err != nil {
		return badBody(c)
	}

	v, opErr := h.Backend.PutTrustedAccessEnrollment(rt.programID, rt.scope, rt.identifier, in.OptIn)
	if opErr != nil {
		return h.writeError(c, opErr)
	}

	return c.JSON(http.StatusOK, trustedAccessEnrollmentToWire(v))
}

type trustedAccessHandoffWire struct {
	ApplicationToken          string `json:"applicationToken"`
	ApplicationTokenExpiresAt string `json:"applicationTokenExpiresAt"`
	EnrollmentURL             string `json:"enrollmentUrl"`
}

func (h *Handler) handleStartTrustedAccessApplication(c *echo.Context, rt trustedAccessRoute) error {
	v, err := h.Backend.StartTrustedAccessApplication(rt.programID, rt.scope, rt.identifier)
	if err != nil {
		return h.writeError(c, err)
	}

	c.Response().Header().Set("Cache-Control", "no-store")

	return c.JSON(http.StatusOK, map[string]any{
		"result": map[string]any{"providerHandoff": trustedAccessHandoffWire{
			ApplicationToken:          v.Token,
			ApplicationTokenExpiresAt: v.ExpiresAt.Format(time.RFC3339),
			EnrollmentURL:             v.EnrollmentURL,
		}},
	})
}
