package azuretable

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/azureauth"
	"github.com/blackbirdworks/gopherstack/pkgs/odatatable"
	"github.com/blackbirdworks/gopherstack/pkgs/strs"
)

const (
	accountSASService = "t"
	rtService         = "s"
	rtTable           = "c"
	rtObject          = "o"
	bearerPrefix      = "Bearer "
)

type sasGrantKey struct{}

// sasGrant is what a verified SAS lets the rest of the request do.
type sasGrant struct {
	permissions string
	table       string
	startPK     string
	startRK     string
	endPK       string
	endRK       string
}

func (h *Handler) nowUTC() time.Time {
	if h.clock != nil {
		return h.clock().UTC()
	}

	return time.Now().UTC()
}

// SetClock replaces the clock used for SAS validity windows and request-date checks.
func (h *Handler) SetClock(clock func() time.Time) { h.clock = clock }

// authorize verifies the Shared Key / Shared Key Lite signature or SAS of a request when VerifySignatures is
// on. Anonymous requests are refused; a bearer token is accepted unvalidated. A verified SAS grant is returned
// in the request context for the range checks of the entity operations.
func (h *Handler) authorize(r *http.Request, account string) (*http.Request, *azureauth.Failure) {
	if !h.VerifySignatures {
		return r, nil
	}

	key, known := azureauth.LookupKey(h.AccountKeys, account)
	authz := r.Header.Get("Authorization")

	switch {
	case strings.HasPrefix(authz, bearerPrefix):
		return r, nil
	case authz != "":
		if !strings.HasPrefix(authz, "SharedKey ") && !strings.HasPrefix(authz, "SharedKeyLite ") {
			return r, azureauth.AuthFailed(
				"Server failed to authenticate the request. The authorization scheme is not supported.",
			)
		}

		if !known || !azureauth.VerifyRequestSignature(key, account, r, h.nowUTC(), azureauth.StyleTable) {
			return r, azureauth.BadSignature()
		}

		return r, nil
	case r.URL.Query().Get("sig") != "":
		if !known {
			return r, azureauth.AuthFailed(
				"Server failed to authenticate the request. The account is not known to this emulator.",
			)
		}

		return h.authorizeSAS(r, key, account)
	default:
		return r, azureauth.AuthFailed("Server failed to authenticate the request. " +
			"Make sure the value of Authorization header is formed correctly including the signature.")
	}
}

func requestTable(r *http.Request) string {
	_, resource := splitPath(r.URL.Path)
	kind, name, inner := parseResource(resource)

	switch kind {
	case resourceTablesItem:
		t, _ := unquoteODataString(inner)

		return t
	case resourceEntityCollection, resourceEntityItem:
		return name
	default:
		return ""
	}
}

func (h *Handler) authorizeSAS(r *http.Request, key, account string) (*http.Request, *azureauth.Failure) {
	table := requestTable(r)

	grant, fail := azureauth.VerifySAS(azureauth.SASRequest{
		Request: r, Now: h.nowUTC(), Key: key, Account: account, Service: accountSASService,
		ServiceToSign: func(q url.Values) string {
			return strings.Join([]string{
				q.Get("sp"), q.Get("st"), q.Get("se"), "/table/" + account + "/" + q.Get("tn"),
				q.Get("si"), q.Get("sip"), q.Get("spr"), q.Get("sv"),
				q.Get("spk"), q.Get("srk"), q.Get("epk"), q.Get("erk"),
			}, "\n")
		},
		LookupPolicy: func(id string) (azureauth.Policy, bool) {
			return h.storedPolicy(r.URL.Query().Get("tn"), id)
		},
	})
	if fail != nil {
		return r, fail
	}

	q := r.URL.Query()
	op := operationFor(r)
	perms, rtypes := requiredPermissions(op, r)

	if !grant.Account && op != opBatch && (table == "" || !strs.Equal(q.Get("tn"), table)) {
		return r, azureauth.PermissionMismatch()
	}

	if grant.Account && !strings.ContainsAny(grant.ResourceTypes, rtypes) {
		return r, azureauth.PermissionMismatch()
	}

	if op != opBatch && (perms == "" || !hasAll(grant.Permissions, perms, grant.Account)) {
		return r, azureauth.PermissionMismatch()
	}

	sg := sasGrant{permissions: grant.Permissions}
	if !grant.Account {
		sg.table = q.Get("tn")
		sg.startPK, sg.startRK, sg.endPK, sg.endRK = q.Get("spk"), q.Get("srk"), q.Get("epk"), q.Get("erk")
	}

	r = r.WithContext(context.WithValue(r.Context(), sasGrantKey{}, sg))

	if !sg.allowsEntityRequest(r) {
		return r, azureauth.PermissionMismatch()
	}

	return r, nil
}

// hasAll reports whether granted has every letter of need, except that a "|" alternative list (any one of the
// letters before it) is used for operations satisfied by several permissions.
func hasAll(granted, need string, _ bool) bool {
	if alt, ok := strings.CutPrefix(need, "|"); ok {
		return strings.ContainsAny(granted, alt)
	}

	for _, c := range need {
		if !strings.ContainsRune(granted, c) {
			return false
		}
	}

	return true
}

func (h *Handler) storedPolicy(table, id string) (azureauth.Policy, bool) {
	if table == "" {
		return azureauth.Policy{}, false
	}

	ids, err := h.Backend.GetTableACL(table)
	if err != nil {
		return azureauth.Policy{}, false
	}

	for _, si := range ids {
		if si.ID == id {
			return azureauth.Policy{
				Permission: si.AccessPolicy.Permission, Start: si.AccessPolicy.Start, Expiry: si.AccessPolicy.Expiry,
			}, true
		}
	}

	return azureauth.Policy{}, false
}

// requiredPermissions returns the permission letters a SAS needs for the request ("|xy" means any one of x, y;
// otherwise all) and the account SAS resource types of which one must be granted. Letters follow the Table
// service tables of "Create a service SAS" and "Create an account SAS"; the resource type of the table
// operations the account SAS tables leave open (Query Tables, ACL) accepts service or container.
func requiredPermissions(op string, r *http.Request) (string, string) {
	switch op {
	case opListTables, opGetTable:
		return "|rl", rtService + rtTable
	case opGetServiceProperties, opGetServiceStats:
		return "|r", rtService
	case opSetServiceProperties:
		return "|w", rtService
	case opCreateTable:
		return "|acw", rtTable
	case opDeleteTable:
		return "|d", rtTable
	case opGetTableACL:
		return "|r", rtService + rtTable
	case opSetTableACL:
		return "|w", rtService + rtTable
	case opQueryEntities, opGetEntity:
		return "r", rtObject
	case opInsertEntity:
		return "a", rtObject
	case opReplaceEntity, opMergeEntity:
		if r.Header.Get("If-Match") == "" {
			return "au", rtObject
		}

		return "u", rtObject
	case opDeleteEntity:
		return "d", rtObject
	case opBatch:
		return "", rtObject
	default:
		return "", ""
	}
}

// batchPermissions is the permission letters a batch operation needs of a SAS.
func batchPermissions(op odatatable.BatchOp) string {
	switch op.Kind {
	case odatatable.BatchInsert:
		return "a"
	case odatatable.BatchReplace, odatatable.BatchMerge:
		if op.IfMatch == "" {
			return "au"
		}

		return "u"
	case odatatable.BatchDelete:
		return "d"
	case odatatable.BatchRetrieve, odatatable.BatchQuery:
		return "r"
	default:
		return ""
	}
}

func grantFrom(r *http.Request) (sasGrant, bool) {
	g, ok := r.Context().Value(sasGrantKey{}).(sasGrant)

	return g, ok
}

// allowsKey reports whether (pk, rk) lies in the SAS entity range.
func (g sasGrant) allowsKey(pk, rk string) bool {
	if g.startPK != "" && (pk < g.startPK || (pk == g.startPK && rk < g.startRK)) {
		return false
	}

	return g.endPK == "" || pk < g.endPK || (pk == g.endPK && (g.endRK == "" || rk <= g.endRK))
}

// allowsEntityRequest checks the entity key a point operation addresses; insert, query and batch are checked
// where their keys are known.
func (g sasGrant) allowsEntityRequest(r *http.Request) bool {
	_, resource := splitPath(r.URL.Path)

	kind, _, inner := parseResource(resource)
	if kind != resourceEntityItem {
		return true
	}

	pk, rk, ok := parseEntityKeyPredicate(inner)

	return !ok || g.allowsKey(pk, rk)
}

// checkSASKey rejects a key outside the request's SAS entity range; requests without a SAS pass.
func (h *Handler) checkSASKey(r *http.Request, pk, rk string) bool {
	g, ok := grantFrom(r)

	return !ok || g.allowsKey(pk, rk)
}

// checkSASBatch applies the per-operation permissions and entity range of a SAS to a batch.
func (h *Handler) checkSASBatch(r *http.Request, ops []odatatable.WireBatchOp) bool {
	g, ok := grantFrom(r)
	if !ok {
		return true
	}

	for _, o := range ops {
		if (g.table != "" && !strs.Equal(g.table, o.Table)) ||
			!hasAll(g.permissions, batchPermissions(o.Op), false) || !g.allowsKey(o.Op.PartitionKey, o.Op.RowKey) {
			return false
		}
	}

	return true
}
