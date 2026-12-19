package azureauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// MaxDateSkew is how far a request's x-ms-date may drift from the server clock.
	MaxDateSkew = 15 * time.Minute

	// SASEncryptionScopeFrom is the first SAS version whose account string-to-sign carries ses.
	SASEncryptionScopeFrom = "2020-12-06"

	sasMinVersion    = "2015-04-05"
	sasMaxVersion    = "2026-12-06"
	sasVersionLayout = "2006-01-02"
	sasHTTPSOnly     = "https"
	sasHTTPSAndHTTP  = "https,http"
)

// Failure is a rejected authentication or authorization attempt.
type Failure struct {
	Code    string
	Message string
	Status  int
}

// AuthFailed is the 403 AuthenticationFailed failure.
func AuthFailed(msg string) *Failure {
	return &Failure{Status: http.StatusForbidden, Code: "AuthenticationFailed", Message: msg}
}

// PermissionMismatch is the 403 AuthorizationPermissionMismatch failure.
func PermissionMismatch() *Failure {
	return &Failure{
		Status: http.StatusForbidden, Code: "AuthorizationPermissionMismatch",
		Message: "This request is not authorized to perform this operation using this permission.",
	}
}

// BadSignature is the AuthenticationFailed failure for a wrong shared key or SAS signature.
func BadSignature() *Failure {
	return AuthFailed("Server failed to authenticate the request. " +
		"Make sure the value of Authorization header is formed correctly including the signature.")
}

// ParseAccountKeys parses "account=base64key,account2=key2" into a map.
func ParseAccountKeys(spec string) map[string]string {
	out := make(map[string]string)

	for part := range strings.SplitSeq(spec, ",") {
		name, key, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && name != "" && key != "" {
			out[name] = key
		}
	}

	return out
}

// LookupKey returns the key of account: the configured one, else the well-known development key.
func LookupKey(configured map[string]string, account string) (string, bool) {
	if k, ok := configured[account]; ok {
		return k, true
	}

	if account == DefaultAccountName {
		return DefaultAccountKey, true
	}

	return "", false
}

// HMACSignature returns the base64 HMAC-SHA256 of toSign under the base64 key.
func HMACSignature(key, toSign string) (string, bool) {
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		return "", false
	}

	mac := hmac.New(sha256.New, raw)
	_, _ = mac.Write([]byte(toSign))

	return base64.StdEncoding.EncodeToString(mac.Sum(nil)), true
}

// SignatureEqual compares two signatures in constant time.
func SignatureEqual(want, got string) bool { return hmac.Equal([]byte(want), []byte(got)) }

// SharedKeyStyle selects the Shared Key string-to-sign family.
type SharedKeyStyle int

const (
	// StyleBlobQueue is the Blob/Queue/File form (SharedKey with canonicalized headers).
	StyleBlobQueue SharedKeyStyle = iota
	// StyleTable is the Table form: the date, the resource and only the comp query parameter.
	StyleTable
)

// VerifyRequestSignature checks the SharedKey or SharedKeyLite signature of r. The header's account must be
// account and the request date within MaxDateSkew of now. Both canonical resource forms are accepted: SDKs
// sign "/<account>" plus the whole URL path (the account twice for path-style URLs), others drop the path's
// account.
func VerifyRequestSignature(key, account string, r *http.Request, now time.Time, style SharedKeyStyle) bool {
	auth, ok := ParseAuthorizationHeader(r.Header.Get("Authorization"))
	if !ok || auth.Account != account || !requestDateFresh(r, now) {
		return false
	}

	stripped := CanonicalizedResource(auth.Account, r.URL)

	for _, resource := range []string{stripped, fullPathResource(auth.Account, r.URL, stripped)} {
		var toSign string

		switch {
		case style == StyleTable:
			toSign = tableStringToSign(r, resource, auth.Scheme == SchemeSharedKeyLite)
		case auth.Scheme == SchemeSharedKeyLite:
			toSign = sharedKeyLiteStringToSign(r, resource)
		default:
			toSign = sharedKeyStringToSign(r, resource)
		}

		if want, signed := HMACSignature(key, toSign); signed && SignatureEqual(want, auth.Signature) {
			return true
		}
	}

	return false
}

func requestDateFresh(r *http.Request, now time.Time) bool {
	raw := r.Header.Get("X-Ms-Date")
	if raw == "" {
		raw = r.Header.Get("Date")
	}

	when, err := http.ParseTime(raw)
	if err != nil {
		return false
	}

	skew := now.Sub(when)

	return skew <= MaxDateSkew && skew >= -MaxDateSkew
}

func requestDate(r *http.Request) string {
	if d := r.Header.Get("X-Ms-Date"); d != "" {
		return d
	}

	return r.Header.Get("Date")
}

func dateField(r *http.Request) string {
	if r.Header.Get("X-Ms-Date") != "" {
		return ""
	}

	return r.Header.Get("Date")
}

func sharedKeyStringToSign(r *http.Request, resource string) string {
	length := ""
	if r.ContentLength > 0 {
		length = strconv.FormatInt(r.ContentLength, 10)
	}

	return strings.Join([]string{
		r.Method,
		r.Header.Get("Content-Encoding"),
		r.Header.Get("Content-Language"),
		length,
		r.Header.Get("Content-MD5"),
		r.Header.Get("Content-Type"),
		dateField(r),
		r.Header.Get("If-Modified-Since"),
		r.Header.Get("If-Match"),
		r.Header.Get("If-None-Match"),
		r.Header.Get("If-Unmodified-Since"),
		r.Header.Get("Range"),
		CanonicalizedHeaders(r) + resource,
	}, "\n")
}

func sharedKeyLiteStringToSign(r *http.Request, resource string) string {
	return strings.Join([]string{
		r.Method,
		r.Header.Get("Content-MD5"),
		r.Header.Get("Content-Type"),
		dateField(r),
		CanonicalizedHeaders(r) + compOnlyResource(r, resource),
	}, "\n")
}

// tableStringToSign follows the Table service forms: Shared Key Lite signs "Date\nResource"; Shared Key signs
// "VERB\nContent-MD5\nContent-Type\nDate\nResource"; both reduce the resource to the comp query parameter.
func tableStringToSign(r *http.Request, resource string, lite bool) string {
	res := compOnlyResource(r, resource)
	if lite {
		return requestDate(r) + "\n" + res
	}

	return strings.Join([]string{
		r.Method, r.Header.Get("Content-MD5"), r.Header.Get("Content-Type"), requestDate(r), res,
	}, "\n")
}

func compOnlyResource(r *http.Request, resource string) string {
	path, _, _ := strings.Cut(resource, "\n")
	if comp := r.URL.Query().Get("comp"); comp != "" {
		path += "?comp=" + comp
	}

	return path
}

func fullPathResource(account string, u *url.URL, stripped string) string {
	_, query, _ := strings.Cut(stripped, "\n")
	if query != "" {
		query = "\n" + query
	}

	return "/" + account + u.EscapedPath() + query
}

// SupportedSASVersion reports whether v is a SAS version this emulator understands.
func SupportedSASVersion(v string) bool {
	if _, err := time.Parse(sasVersionLayout, v); err != nil {
		return false
	}

	return v >= sasMinVersion && v <= sasMaxVersion
}

// ParseSASTime parses the time layouts a SAS start or expiry may use.
func ParseSASTime(v string) (time.Time, bool) {
	layouts := []string{"2006-01-02T15:04:05.0000000Z", "2006-01-02T15:04:05Z", "2006-01-02T15:04Z", "2006-01-02"}

	for _, layout := range layouts {
		if t, err := time.Parse(layout, v); err == nil {
			return t, true
		}
	}

	return time.Time{}, false
}

// AccountSASStringToSign is the account SAS string-to-sign of the query's version.
func AccountSASStringToSign(account string, q url.Values) string {
	fields := []string{
		account, q.Get("sp"), q.Get("ss"), q.Get("srt"), q.Get("st"), q.Get("se"),
		q.Get("sip"), q.Get("spr"), q.Get("sv"),
	}
	if q.Get("sv") >= SASEncryptionScopeFrom {
		fields = append(fields, q.Get("ses"))
	}

	return strings.Join(append(fields, ""), "\n")
}

// CheckSASWindow enforces the validity window, protocol and caller IP restrictions of a SAS.
func CheckSASWindow(r *http.Request, q url.Values, now time.Time, start, expiry string) *Failure {
	if start != "" {
		if st, ok := ParseSASTime(start); !ok || now.Before(st) {
			return AuthFailed("Server failed to authenticate the request. The SAS is not yet valid.")
		}
	}

	if expiry != "" {
		if se, ok := ParseSASTime(expiry); !ok || !now.Before(se) {
			return AuthFailed("Server failed to authenticate the request. The SAS has expired.")
		}
	}

	switch q.Get("spr") {
	case "", sasHTTPSAndHTTP:
	case sasHTTPSOnly:
		if r.TLS == nil {
			return AuthFailed("Server failed to authenticate the request. The SAS only permits HTTPS.")
		}
	default:
		return AuthFailed("Server failed to authenticate the request. The SAS protocol is not valid.")
	}

	if sip := q.Get("sip"); sip != "" && !IPInRange(sip, r.RemoteAddr) {
		return AuthFailed("Server failed to authenticate the request. The caller IP is outside the SAS IP range.")
	}

	return nil
}

// IPInRange reports whether remote is the single address or inside the inclusive a-b range of spec.
func IPInRange(spec, remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}

	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}

	lo, hi, isRange := strings.Cut(spec, "-")
	if !isRange {
		return ip.Equal(net.ParseIP(lo))
	}

	a, b := net.ParseIP(lo).To16(), net.ParseIP(hi).To16()
	ip = ip.To16()

	return a != nil && b != nil && ip != nil && strings.Compare(string(a), string(ip)) <= 0 &&
		strings.Compare(string(ip), string(b)) <= 0
}

// Policy is a stored access policy as a SAS sees it.
type Policy struct {
	Permission string
	Start      string
	Expiry     string
}

// ResolvePolicy fills the SAS fields a stored access policy supplies; a field present in both is rejected.
func ResolvePolicy(pol Policy, perms, start, expiry string) (string, string, string, *Failure) {
	if (perms != "" && pol.Permission != "") || (start != "" && pol.Start != "") ||
		(expiry != "" && pol.Expiry != "") {
		return "", "", "", &Failure{
			Status: http.StatusBadRequest, Code: "InvalidAuthenticationInfo",
			Message: "A field is set in both the SAS and the stored access policy.",
		}
	}

	return firstNonEmpty(perms, pol.Permission), firstNonEmpty(start, pol.Start), firstNonEmpty(expiry, pol.Expiry), nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}

	return b
}

// SASGrant is what a verified SAS allows.
type SASGrant struct {
	Permissions   string
	Services      string
	ResourceTypes string
	Account       bool
}

// SASRequest describes a SAS-authorized request to verify.
type SASRequest struct {
	Request *http.Request
	Now     time.Time
	// ServiceToSign builds the service SAS string-to-sign from the query.
	ServiceToSign func(q url.Values) string
	// LookupPolicy resolves the stored access policy named by si.
	LookupPolicy func(id string) (Policy, bool)
	Key          string
	Account      string
	// Service is the account SAS service letter (b, q, t, f) the emulator answers for.
	Service string
}

// VerifySAS checks version, signature, stored access policy, validity window and (for account SAS) service of a
// SAS. It does not check operation permissions: the caller compares the returned grant with what the
// operation needs.
func VerifySAS(in SASRequest) (SASGrant, *Failure) {
	q := in.Request.URL.Query()
	if !SupportedSASVersion(q.Get("sv")) {
		return SASGrant{}, AuthFailed("Server failed to authenticate the request. The SAS version is not supported.")
	}

	account := q.Get("ss") != ""

	var toSign string
	if account {
		toSign = AccountSASStringToSign(in.Account, q)
	} else {
		toSign = in.ServiceToSign(q)
	}

	sig, ok := HMACSignature(in.Key, toSign)
	if !ok || !SignatureEqual(sig, q.Get("sig")) {
		return SASGrant{}, BadSignature()
	}

	perms, start, expiry := q.Get("sp"), q.Get("st"), q.Get("se")

	if id := q.Get("si"); id != "" && !account {
		pol, found := in.LookupPolicy(id)
		if !found {
			return SASGrant{}, AuthFailed(
				"Server failed to authenticate the request. The signed identifier was not found.",
			)
		}

		var fail *Failure
		if perms, start, expiry, fail = ResolvePolicy(pol, perms, start, expiry); fail != nil {
			return SASGrant{}, fail
		}
	}

	if expiry == "" {
		return SASGrant{}, AuthFailed("Server failed to authenticate the request. The SAS has no expiry.")
	}

	if fail := CheckSASWindow(in.Request, q, in.Now, start, expiry); fail != nil {
		return SASGrant{}, fail
	}

	if account && !strings.Contains(q.Get("ss"), in.Service) {
		return SASGrant{}, PermissionMismatch()
	}

	return SASGrant{Permissions: perms, Account: account, Services: q.Get("ss"), ResourceTypes: q.Get("srt")}, nil
}
