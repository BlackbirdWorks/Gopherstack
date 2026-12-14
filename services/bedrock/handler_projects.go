package bedrock

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
)

const (
	segProjects      = "projects"
	segV1            = "v1"
	segDataRetention = "data_retention"
	segStorage       = "storage"
	segOrgStorage    = "organization-storage"
	segArchive       = "archive"

	opCreateProject = "CreateProject"
	opGetProject    = "GetProject"
	opListProjects  = "ListProjects"
	opUpdateProject = "UpdateProject"
	opArchiveProj   = "ArchiveProject"
)

// projectRoute is a matched project or retention-storage request.
type projectRoute struct {
	op         string
	scope      string
	identifier string
	provider   string
}

// pathSegments splits the escaped request path so an ARN encoded as one segment stays whole.
func pathSegments(r *http.Request) []string {
	raw := strings.Trim(r.URL.EscapedPath(), "/")
	if raw == "" {
		return nil
	}

	segs := strings.Split(raw, "/")
	for i, s := range segs {
		if d, err := url.PathUnescape(s); err == nil {
			segs[i] = d
		}
	}

	return segs
}

func matchProjectRoute(segs []string, method string) (projectRoute, bool) {
	if len(segs) == 0 {
		return projectRoute{}, false
	}

	switch segs[0] {
	case segProjects:
		return matchProjectCRUD(segs, method)
	case segV1:
		return matchRetentionStorage(segs, method)
	default:
		return projectRoute{}, false
	}
}

func matchProjectCRUD(segs []string, method string) (projectRoute, bool) {
	switch {
	case len(segs) == 1 && method == http.MethodPost:
		return projectRoute{op: opCreateProject}, true
	case len(segs) == 1 && method == http.MethodGet:
		return projectRoute{op: opListProjects}, true
	case len(segs) == 2 && method == http.MethodGet:
		return projectRoute{op: opGetProject, identifier: segs[1]}, true
	case len(segs) == 2 && method == http.MethodPost:
		return projectRoute{op: opUpdateProject, identifier: segs[1]}, true
	case len(segs) == 3 && segs[2] == segArchive && method == http.MethodPost:
		return projectRoute{op: opArchiveProj, identifier: segs[1]}, true
	default:
		return projectRoute{}, false
	}
}

func retentionStorageOps() map[string]map[string]string {
	return map[string]map[string]string{
		retentionScopeAccount: {
			http.MethodGet:    "GetAccountDataRetentionStorage",
			http.MethodPut:    "PutAccountDataRetentionStorage",
			http.MethodDelete: "DeleteAccountDataRetentionStorage",
		},
		retentionScopeOrganization: {
			http.MethodGet:    "GetOrganizationDataRetentionStorage",
			http.MethodPut:    "PutOrganizationDataRetentionStorage",
			http.MethodDelete: "DeleteOrganizationDataRetentionStorage",
		},
		retentionScopeProject: {
			http.MethodGet:    "GetProjectDataRetentionStorage",
			http.MethodPut:    "PutProjectDataRetentionStorage",
			http.MethodDelete: "DeleteProjectDataRetentionStorage",
		},
	}
}

func matchRetentionStorage(segs []string, method string) (projectRoute, bool) {
	var scope, ident, provider string

	switch {
	case len(segs) == 4 && segs[1] == segDataRetention && segs[2] == segStorage:
		scope, provider = retentionScopeAccount, segs[3]
	case len(segs) == 4 && segs[1] == segDataRetention && segs[2] == segOrgStorage:
		scope, provider = retentionScopeOrganization, segs[3]
	case len(segs) == 6 && segs[1] == segProjects && segs[3] == segDataRetention && segs[4] == segStorage:
		scope, ident, provider = retentionScopeProject, segs[2], segs[5]
	default:
		return projectRoute{}, false
	}

	op, ok := retentionStorageOps()[scope][method]
	if !ok {
		return projectRoute{}, false
	}

	return projectRoute{op: op, scope: scope, identifier: ident, provider: provider}, true
}

func extractProjectOperation(r *http.Request) (string, bool) {
	rt, ok := matchProjectRoute(pathSegments(r), r.Method)

	return rt.op, ok
}

func (h *Handler) routeProjects(c *echo.Context, body []byte) (bool, error) {
	r := c.Request()

	rt, ok := matchProjectRoute(pathSegments(r), r.Method)
	if !ok {
		return false, nil
	}

	switch rt.op {
	case opCreateProject:
		return true, h.handleCreateProject(c, body)
	case opGetProject:
		return true, h.handleGetProject(c, rt.identifier)
	case opListProjects:
		return true, h.handleListProjects(c)
	case opUpdateProject:
		return true, h.handleUpdateProject(c, rt.identifier, body)
	case opArchiveProj:
		return true, h.handleArchiveProject(c, rt.identifier)
	default:
		return true, h.routeRetentionStorage(c, rt, body)
	}
}

type projectDataRetentionWire struct {
	Mode string `json:"mode"`
}

type projectWire struct {
	ArchivedAt    string                   `json:"archivedAt,omitempty"`
	Arn           string                   `json:"arn"`
	CreatedAt     string                   `json:"createdAt"`
	DataRetention projectDataRetentionWire `json:"dataRetention"`
	ID            string                   `json:"id"`
	Name          string                   `json:"name"`
	Status        string                   `json:"status"`
}

func projectToWire(p *Project) projectWire {
	w := projectWire{
		Arn:           p.Arn,
		CreatedAt:     p.CreatedAt.Format(time.RFC3339),
		DataRetention: projectDataRetentionWire{Mode: p.DataRetentionMode},
		ID:            p.ID,
		Name:          p.Name,
		Status:        p.Status,
	}

	if p.ArchivedAt != nil {
		w.ArchivedAt = p.ArchivedAt.Format(time.RFC3339)
	}

	return w
}

func badBody(c *echo.Context) error {
	return c.JSON(http.StatusBadRequest, errorResponse("ValidationException", "invalid request body"))
}

type createProjectInput struct {
	DataRetention *projectDataRetentionWire `json:"dataRetention"`
	Name          string                    `json:"name"`
	Tags          []Tag                     `json:"tags"`
}

func (h *Handler) handleCreateProject(c *echo.Context, body []byte) error {
	in, err := parseBody[createProjectInput](body)
	if err != nil {
		return badBody(c)
	}

	var mode string
	if in.DataRetention != nil {
		mode = in.DataRetention.Mode
		if mode == "" {
			return h.writeError(c, validationErr("dataRetention.mode is required"))
		}
	}

	p, opErr := h.Backend.CreateProject(in.Name, mode, in.Tags)
	if opErr != nil {
		return h.writeError(c, opErr)
	}

	return c.JSON(http.StatusOK, projectToWire(p))
}

func (h *Handler) handleGetProject(c *echo.Context, identifier string) error {
	p, err := h.Backend.GetProject(identifier)
	if err != nil {
		return h.writeError(c, err)
	}

	return c.JSON(http.StatusOK, projectToWire(p))
}

func (h *Handler) handleListProjects(c *echo.Context) error {
	q := c.Request().URL.Query()
	maxResults, _ := strconv.Atoi(q.Get("maxResults"))

	list, next, err := h.Backend.ListProjects(q.Get("statusFilter"), maxResults, q.Get("nextToken"))
	if err != nil {
		return h.writeError(c, err)
	}

	summaries := make([]projectWire, 0, len(list))
	for _, p := range list {
		summaries = append(summaries, projectToWire(p))
	}

	resp := map[string]any{"projectSummaries": summaries}
	if next != "" {
		resp["nextToken"] = next
	}

	return c.JSON(http.StatusOK, resp)
}

type updateProjectInput struct {
	DataRetention *projectDataRetentionWire `json:"dataRetention"`
	Name          *string                   `json:"name"`
}

func (h *Handler) handleUpdateProject(c *echo.Context, identifier string, body []byte) error {
	in, err := parseBody[updateProjectInput](body)
	if err != nil {
		return badBody(c)
	}

	var mode *string
	if in.DataRetention != nil {
		mode = &in.DataRetention.Mode
	}

	p, opErr := h.Backend.UpdateProject(identifier, in.Name, mode)
	if opErr != nil {
		return h.writeError(c, opErr)
	}

	return c.JSON(http.StatusOK, projectToWire(p))
}

func (h *Handler) handleArchiveProject(c *echo.Context, identifier string) error {
	p, err := h.Backend.ArchiveProject(identifier)
	if err != nil {
		return h.writeError(c, err)
	}

	return c.JSON(http.StatusOK, projectToWire(p))
}
