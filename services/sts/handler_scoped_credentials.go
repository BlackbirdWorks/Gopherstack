package sts

import (
	"net/http"
	"strconv"
)

const (
	opGetScoped       = "GetScopedCredentials"
	opGetSessionToken = "GetSessionToken"
	opGetCertificate  = "GetCertificate"
	opGetTrustBundles = "GetTrustBundles"
)

func (h *Handler) dispatchGetScopedCredentials(r *http.Request) (*GetScopedCredentialsResponse, error) {
	input := &GetScopedCredentialsInput{
		Policy:                   r.FormValue("Policy"),
		ScopedSessionDescription: r.FormValue("ScopedSessionDescription"),
	}

	for name, dst := range map[string]*int32{
		"DurationSeconds":         &input.DurationSeconds,
		"MinimumSessionTokenSize": &input.MinimumSessionTokenSize,
	} {
		raw := r.FormValue(name)
		if raw == "" {
			continue
		}

		v, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			return nil, ErrInvalidDuration
		}

		*dst = int32(v)
	}

	if key := extractAccessKeyFromAuth(r); key != "" {
		input.CallerSession = h.Backend.LookupSession(key, r.Header.Get("X-Amz-Security-Token"))
	}

	return h.Backend.GetScopedCredentials(input)
}

func (h *Handler) dispatchTokenAction(action string, r *http.Request) (any, error) {
	switch action {
	case opGetScoped:
		return h.dispatchGetScopedCredentials(r)
	case opGetSessionToken:
		return h.dispatchGetSessionToken(r)
	default:
		return h.dispatchGetWebIdentityToken(r)
	}
}
