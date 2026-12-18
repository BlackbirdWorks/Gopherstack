package azurequeue

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/azureauth"
)

const (
	accountSASService = "q"
	rtService         = "s"
	rtQueue           = "c"
	rtObject          = "o"
	bearerPrefix      = "Bearer "
)

func (h *Handler) nowUTC() time.Time {
	if h.clock != nil {
		return h.clock().UTC()
	}

	return time.Now().UTC()
}

// SetClock replaces the clock used for SAS validity windows and request-date checks.
func (h *Handler) SetClock(clock func() time.Time) { h.clock = clock }

// authorize verifies the Shared Key signature or SAS of a request when VerifySignatures is on. Anonymous
// requests are refused (queues have no public access); a bearer token is accepted unvalidated.
func (h *Handler) authorize(r *http.Request, account, queue string) *azureauth.Failure {
	if !h.VerifySignatures {
		return nil
	}

	key, known := azureauth.LookupKey(h.AccountKeys, account)
	authz := r.Header.Get("Authorization")

	switch {
	case strings.HasPrefix(authz, bearerPrefix):
		return nil
	case authz != "":
		if !strings.HasPrefix(authz, "SharedKey ") && !strings.HasPrefix(authz, "SharedKeyLite ") {
			return azureauth.AuthFailed(
				"Server failed to authenticate the request. The authorization scheme is not supported.",
			)
		}

		if !known || !azureauth.VerifyRequestSignature(key, account, r, h.nowUTC(), azureauth.StyleBlobQueue) {
			return azureauth.BadSignature()
		}

		return nil
	case r.URL.Query().Get("sig") != "":
		if !known {
			return azureauth.AuthFailed(
				"Server failed to authenticate the request. The account is not known to this emulator.",
			)
		}

		return h.authorizeSAS(r, key, account, queue)
	default:
		return azureauth.AuthFailed("Server failed to authenticate the request. " +
			"Make sure the value of Authorization header is formed correctly including the signature.")
	}
}

func (h *Handler) authorizeSAS(r *http.Request, key, account, queue string) *azureauth.Failure {
	grant, fail := azureauth.VerifySAS(azureauth.SASRequest{
		Request: r, Now: h.nowUTC(), Key: key, Account: account, Service: accountSASService,
		ServiceToSign: func(q url.Values) string {
			return strings.Join([]string{
				q.Get("sp"), q.Get("st"), q.Get("se"), "/queue/" + account + "/" + queue,
				q.Get("si"), q.Get("sip"), q.Get("spr"), q.Get("sv"),
			}, "\n")
		},
		LookupPolicy: func(id string) (azureauth.Policy, bool) { return h.storedPolicy(queue, id) },
	})
	if fail != nil {
		return fail
	}

	perms, rtype := requiredPermissions(operationFor(r))
	if perms == "" || !strings.ContainsAny(grant.Permissions, perms) {
		return azureauth.PermissionMismatch()
	}

	if grant.Account && !strings.Contains(grant.ResourceTypes, rtype) {
		return azureauth.PermissionMismatch()
	}

	if !grant.Account && queue == "" {
		return azureauth.PermissionMismatch()
	}

	return nil
}

func (h *Handler) storedPolicy(queue, id string) (azureauth.Policy, bool) {
	ids, err := h.Backend.GetQueueACL(queue)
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

// requiredPermissions lists the SAS permission letters of which one authorises op and the account SAS
// resource type it needs; empty permissions mean no SAS may drive it. Letters follow the Queue service
// permission tables of "Create a service SAS" and "Create an account SAS"; Clear Messages accepting Process
// for a service SAS is an assumption (the tables do not list it).
func requiredPermissions(op string) (string, string) {
	switch op {
	case opListQueues, opGetServiceProperties, opGetServiceStats:
		return "rl", rtService
	case opSetServiceProperties:
		return "w", rtService
	case opCreateQueue:
		return "cw", rtQueue
	case opDeleteQueue:
		return "d", rtQueue
	case opQueueExists, opGetQueueMetadata, opGetQueueACL:
		return "r", rtQueue
	case opSetQueueMetadata, opSetQueueACL:
		return "w", rtQueue
	case opPutMessage:
		return "a", rtObject
	case opGetMessages, opDeleteMessage:
		return "p", rtObject
	case opPeekMessages:
		return "r", rtObject
	case opUpdateMessage:
		return "u", rtObject
	case opClearMessages:
		return "dp", rtObject
	default:
		return "", ""
	}
}
