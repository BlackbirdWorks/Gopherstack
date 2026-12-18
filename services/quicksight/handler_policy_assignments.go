package quicksight

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/labstack/echo/v5"
)

const (
	segPolicyMgmtAccountID = 2

	opBatchDeletePolicyAssignmentByPolicy = "BatchDeletePolicyAssignmentByPolicy"
	opBatchPutPolicyAssignmentByPolicy    = "BatchPutPolicyAssignmentByPolicy"
	opDeletePolicyAssignment              = "DeletePolicyAssignment"
	opGetPolicyAssignment                 = "GetPolicyAssignment"
	opPutPolicyAssignment                 = "PutPolicyAssignment"
	opListPrincipalsForPolicy             = "ListPrincipalsForPolicy"

	pathSegPolicyMgmt        = "governance-policy-mgmt"
	pathSegPolicyAssignments = "policy-assignments"
	pathSegByPolicy          = "by-policy"
	pathSegBatchPut          = "batch-put"

	quicksightPolicyMgmtPathPrefix = "/governance-policy-mgmt/"

	keyPrincipalArn       = "PrincipalArn"
	keyPrincipalArns      = "PrincipalArns"
	keyExistingPolicyArn  = "ExistingPolicyArn"
	keyReplacedPolicyArn  = "ReplacedPolicyArn"
	keyRevision           = "Revision"
	keyPolicyName         = "PolicyName"
	keyPolicyType         = "PolicyType"
	keyPrincipalType      = "PrincipalType"
	keyPrincipals         = "Principals"
	keyAssignments        = "Assignments"
	keySuccess            = "Success"
	keyUpdatedAtPolicy    = "UpdatedAt"
	keyErrorMessageCommon = "ErrorMessage"
)

func policyAssignmentOps() []string {
	return []string{
		opBatchDeletePolicyAssignmentByPolicy, opBatchPutPolicyAssignmentByPolicy, opDeletePolicyAssignment,
		opGetPolicyAssignment, opPutPolicyAssignment, opListPrincipalsForPolicy,
	}
}

func isPolicyAssignmentOp(op string) bool {
	return slices.Contains(policyAssignmentOps(), op)
}

// classifyPolicyAssignmentPaths routes
// /governance-policy-mgmt/accounts/{id}/policy-assignments[/{by-policy|batch-delete|batch-put}].
func classifyPolicyAssignmentPaths(method string, segs []string) (string, string) {
	const (
		nRoot = 4
		nSub  = 5
	)

	n := len(segs)
	if n < nRoot || segs[1] != pathSegAccounts || segs[3] != pathSegPolicyAssignments {
		return opUnknown, ""
	}

	accountID := seg(segs, segPolicyMgmtAccountID)

	if n == nRoot {
		switch method {
		case http.MethodPut:
			return opPutPolicyAssignment, accountID
		case http.MethodGet:
			return opGetPolicyAssignment, accountID
		case http.MethodDelete:
			return opDeletePolicyAssignment, accountID
		}

		return opUnknown, ""
	}

	if n != nSub {
		return opUnknown, ""
	}

	switch {
	case segs[4] == pathSegByPolicy && method == http.MethodGet:
		return opListPrincipalsForPolicy, accountID
	case segs[4] == pathSegBatchDelete && method == http.MethodPost:
		return opBatchDeletePolicyAssignmentByPolicy, accountID
	case segs[4] == pathSegBatchPut && method == http.MethodPost:
		return opBatchPutPolicyAssignmentByPolicy, accountID
	}

	return opUnknown, ""
}

func (h *Handler) dispatchPolicyAssignment(c *echo.Context, op string) error {
	switch op {
	case opPutPolicyAssignment:
		return h.handlePutPolicyAssignment(c)
	case opGetPolicyAssignment:
		return h.handleGetPolicyAssignment(c)
	case opDeletePolicyAssignment:
		return h.handleDeletePolicyAssignment(c)
	case opListPrincipalsForPolicy:
		return h.handleListPrincipalsForPolicy(c)
	case opBatchPutPolicyAssignmentByPolicy:
		return h.handleBatchPutPolicyAssignments(c)
	case opBatchDeletePolicyAssignmentByPolicy:
		return h.handleBatchDeletePolicyAssignments(c)
	}

	return writeError(c, http.StatusNotImplemented, "UnsupportedOperationException", "operation not implemented: "+op)
}

// optInt64 returns a pointer to a JSON number field, or nil when absent.
func optInt64(body map[string]any, key string) *int64 {
	if _, ok := body[key]; !ok {
		return nil
	}

	v := int64Field(body, key)

	return &v
}

// queryRevision reads an optional integer query parameter.
func queryRevision(c *echo.Context, key string) *int64 {
	raw := queryParam(c, key)
	if raw == "" {
		return nil
	}

	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil
	}

	return &n
}

// pascalPaging reads the MaxResults/NextToken query parameters (capitalised, unlike the
// max-results/next-token form most other QuickSight list operations use).
func pascalPaging(c *echo.Context) (int32, string) {
	n, _ := strconv.ParseInt(queryParam(c, "MaxResults"), 10, 32)

	return int32(n), queryParam(c, "NextToken")
}

func (h *Handler) handlePutPolicyAssignment(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	res, err := h.Backend.PutPolicyAssignment(strField(body, keyPolicyArn), PolicyAssignmentPut{
		PrincipalArn:      strField(body, keyPrincipalArn),
		ExistingPolicyArn: strField(body, keyExistingPolicyArn),
		Revision:          optInt64(body, keyRevision),
	})
	if err != nil {
		return httpErr(c, err)
	}

	resp := map[string]any{keyPolicyArn: strField(body, keyPolicyArn), keyRevision: res.Revision}
	if res.ReplacedPolicyArn != "" {
		resp[keyReplacedPolicyArn] = res.ReplacedPolicyArn
	}

	return writeJSON(c, http.StatusOK, resp)
}

func (h *Handler) handleGetPolicyAssignment(c *echo.Context) error {
	a, err := h.Backend.GetPolicyAssignment(queryParam(c, keyPolicyType), queryParam(c, keyPrincipalArn))
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keyPolicyArn: a.PolicyArn, keyPolicyName: a.PolicyName, keyRevision: a.Revision,
		keyUpdatedAtPolicy: a.UpdatedAt.Unix(),
	})
}

func (h *Handler) handleDeletePolicyAssignment(c *echo.Context) error {
	err := h.Backend.DeletePolicyAssignment(
		queryParam(c, keyPolicyArn), queryParam(c, keyPrincipalArn), queryRevision(c, keyRevision))
	if err != nil {
		return httpErr(c, err)
	}

	return writeJSON(c, http.StatusOK, map[string]any{})
}

func (h *Handler) handleListPrincipalsForPolicy(c *echo.Context) error {
	maxResults, nextToken := pascalPaging(c)

	items, next, err := h.Backend.ListPrincipalsForPolicy(
		queryParam(c, keyPolicyArn), queryParam(c, keyPrincipalType), maxResults, nextToken)
	if err != nil {
		return httpErr(c, err)
	}

	principals := make([]map[string]any, 0, len(items))
	for _, a := range items {
		principals = append(principals, map[string]any{
			keyPrincipalArn: a.PrincipalArn, keyPrincipalType: a.PrincipalTyp,
			keyUpdatedAtPolicy: a.UpdatedAt.Unix(), keyRevision: a.Revision,
		})
	}

	resp := map[string]any{keyPrincipals: principals}
	if next != "" {
		resp[keyNextToken] = next
	}

	return writeJSON(c, http.StatusOK, resp)
}

func failuresToMaps(failed []PolicyAssignmentFailure) []map[string]any {
	out := make([]map[string]any, 0, len(failed))
	for _, f := range failed {
		out = append(out, map[string]any{
			keyPrincipalArn: f.PrincipalArn, keyErrorCode: f.ErrorCode, keyErrorMessageCommon: f.ErrorMessage,
		})
	}

	return out
}

func (h *Handler) handleBatchPutPolicyAssignments(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	raw, _ := body[keyAssignments].([]any)
	entries := make([]PolicyAssignmentPut, 0, len(raw))

	for _, r := range raw {
		m, _ := r.(map[string]any)
		entries = append(entries, PolicyAssignmentPut{
			PrincipalArn:      strField(m, keyPrincipalArn),
			ExistingPolicyArn: strField(m, keyExistingPolicyArn),
			Revision:          optInt64(m, keyRevision),
		})
	}

	ok, failed, err := h.Backend.BatchPutPolicyAssignments(strField(body, keyPolicyArn), entries)
	if err != nil {
		return httpErr(c, err)
	}

	success := make([]map[string]any, 0, len(ok))

	for _, s := range ok {
		m := map[string]any{keyPrincipalArn: s.PrincipalArn, keyRevision: s.Revision}
		if s.ReplacedPolicyArn != "" {
			m[keyReplacedPolicyArn] = s.ReplacedPolicyArn
		}

		success = append(success, m)
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keyPolicyArn: strField(body, keyPolicyArn), keySuccess: success, keyErrors: failuresToMaps(failed),
	})
}

func (h *Handler) handleBatchDeletePolicyAssignments(c *echo.Context) error {
	body, err := readBody(c)
	if err != nil {
		return writeError(c, http.StatusBadRequest, errInvalidParam, errInvalidBody)
	}

	ok, failed, err := h.Backend.BatchDeletePolicyAssignments(
		strField(body, keyPolicyArn), strSliceField(body, keyPrincipalArns))
	if err != nil {
		return httpErr(c, err)
	}

	success := make([]map[string]any, 0, len(ok))
	for _, p := range ok {
		success = append(success, map[string]any{keyPrincipalArn: p})
	}

	return writeJSON(c, http.StatusOK, map[string]any{
		keyPolicyArn: strField(body, keyPolicyArn), keySuccess: success, keyErrors: failuresToMaps(failed),
	})
}
