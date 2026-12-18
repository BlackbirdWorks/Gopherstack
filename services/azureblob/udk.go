package azureblob

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
)

const (
	udkMaxWindow          = 7 * 24 * time.Hour
	udkService            = "b"
	udkTimeLayout         = "2006-01-02T15:04:05Z"
	compUserDelegationKey = "userdelegationkey"
	bearerPrefix          = "Bearer "
	jwtParts              = 3
	guidHexLen            = 32
	maxKeyInfoBytes       = 4096
)

type keyInfoXML struct {
	XMLName xml.Name `xml:"KeyInfo"`
	Start   string   `xml:"Start"`
	Expiry  string   `xml:"Expiry"`
}

type userDelegationKeyXML struct {
	XMLName       xml.Name `xml:"UserDelegationKey"`
	SignedOID     string   `xml:"SignedOid"`
	SignedTID     string   `xml:"SignedTid"`
	SignedStart   string   `xml:"SignedStart"`
	SignedExpiry  string   `xml:"SignedExpiry"`
	SignedService string   `xml:"SignedService"`
	SignedVersion string   `xml:"SignedVersion"`
	Value         string   `xml:"Value"`
}

type udkFields struct{ oid, tid, start, expiry, service, version string }

// deriveUDK is stateless: the key is an HMAC of the account key over the issued fields, so a user delegation SAS
// verifies without stored keys.
func deriveUDK(accountKey string, f udkFields) []byte {
	key, _ := base64.StdEncoding.DecodeString(accountKey)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(strings.Join([]string{"udk", f.oid, f.tid, f.start, f.expiry, f.service, f.version}, "\n")))

	return mac.Sum(nil)
}

// principal reads oid and tid from the bearer token (validated when ValidateToken is set), deriving stable
// values from the token when it carries none.
func (h *Handler) principal(authz string) (string, string) {
	tok := strings.TrimPrefix(authz, bearerPrefix)

	if h.ValidateToken != nil {
		if oid, tid, err := h.ValidateToken(tok); err == nil && oid != "" {
			return oid, tid
		}
	}

	var claims struct {
		OID string `json:"oid"`
		TID string `json:"tid"`
	}

	if parts := strings.Split(tok, "."); len(parts) == jwtParts {
		if raw, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil {
			_ = json.Unmarshal(raw, &claims)
		}
	}

	sum := sha256.Sum256([]byte(tok))
	if claims.OID == "" {
		claims.OID = guidFrom(sum[:16])
	}

	if claims.TID == "" {
		claims.TID = guidFrom(sum[16:])
	}

	return claims.OID, claims.TID
}

func guidFrom(b []byte) string {
	h := hex.EncodeToString(b)

	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:guidHexLen]
}

func errInvalidKeyInfo(msg string) *apiError {
	return &apiError{status: http.StatusBadRequest, code: "InvalidXmlNodeValue", message: msg}
}

// getUserDelegationKey serves Get User Delegation Key (POST /<account>?restype=service&comp=userdelegationkey).
func (h *Handler) getUserDelegationKey(c *echo.Context) error {
	r := c.Request()
	account, _, _ := splitPath(r.URL.Path)

	authz := r.Header.Get("Authorization")
	if !strings.HasPrefix(authz, bearerPrefix) {
		return h.writeAPIError(c, errAuthFailed(
			"Only authentication with Microsoft Entra ID is supported for this operation."))
	}

	key, known := h.accountKey(account)
	if !known {
		return h.writeAPIError(c, errAuthFailed(
			"Server failed to authenticate the request. The account is not known to this emulator."))
	}

	raw, err := io.ReadAll(io.LimitReader(r.Body, maxKeyInfoBytes))
	if err != nil {
		return h.writeError(c, http.StatusBadRequest, "InvalidXmlDocument", "XML specified is not syntactically valid.")
	}

	var ki keyInfoXML
	if err = xml.Unmarshal(raw, &ki); err != nil || ki.Start == "" || ki.Expiry == "" {
		return h.writeError(c, http.StatusBadRequest, "InvalidXmlDocument", "XML specified is not syntactically valid.")
	}

	start, ok1 := parseSASTime(ki.Start)
	expiry, ok2 := parseSASTime(ki.Expiry)

	if !ok1 || !ok2 {
		return h.writeAPIError(c, errInvalidKeyInfo("The value for one of the XML nodes is not in the correct format."))
	}

	start, expiry = start.UTC(), expiry.UTC()
	now := h.nowUTC()

	if !expiry.After(start) {
		return h.writeAPIError(c, errInvalidKeyInfo("Key expiry time must be after the key start time."))
	}

	for _, t := range []time.Time{start, expiry} {
		if t.Sub(now).Abs() > udkMaxWindow {
			return h.writeAPIError(c, errInvalidKeyInfo("Key times must be within seven days of the current date."))
		}
	}

	oid, tid := h.principal(authz)
	f := udkFields{oid, tid, start.Format(udkTimeLayout), expiry.Format(udkTimeLayout), udkService, sasMaxVersion}

	return h.writeXML(c, http.StatusOK, userDelegationKeyXML{
		SignedOID: f.oid, SignedTID: f.tid, SignedStart: f.start, SignedExpiry: f.expiry,
		SignedService: f.service, SignedVersion: f.version,
		Value: base64.StdEncoding.EncodeToString(deriveUDK(key, f)),
	})
}

// verifyUserDelegationSAS checks a SAS signed with a user delegation key (the SDK's SignWithUserDelegation
// layout) and returns its permissions.
func (h *Handler) verifyUserDelegationSAS(
	r *http.Request, t sasToken, key, account, container, blob string,
) (string, *apiError) {
	resource := t.get("sr")

	switch resource {
	case "c":
	case "b", "bs", "bv":
		if blob == "" {
			return "", errAuthorizationFailure()
		}
	default:
		return "", errAuthFailed("Server failed to authenticate the request. The SAS resource type is not supported.")
	}

	f := udkFields{
		oid: t.get("skoid"), tid: t.get("sktid"), start: t.get("skt"), expiry: t.get("ske"),
		service: t.get("sks"), version: t.get("skv"),
	}

	slot := ""

	switch resource {
	case "bs":
		slot = t.get("snapshot")
	case "bv":
		slot = t.get("versionid")
	}

	udk := base64.StdEncoding.EncodeToString(deriveUDK(key, f))
	matched := false

	for _, name := range udkAccountNames(r, account) {
		canonical := "/blob/" + name + "/" + container
		if resource != "c" {
			canonical += "/" + strings.ReplaceAll(blob, "\\", "/")
		}

		fields := []string{
			t.get("sp"), t.get("st"), t.get("se"), canonical, f.oid, f.tid, f.start, f.expiry, f.service, f.version,
			t.get("saoid"), t.get("suoid"), t.get("scid"), t.get("skdutid"), t.get("sduoid"), t.get("sip"),
			t.get("spr"), t.get("sv"), resource, slot, t.get("ses"), "", "",
			t.get("rscc"), t.get("rscd"), t.get("rsce"), t.get("rscl"), t.get("rsct"),
		}

		if sig, ok := sasSignature(udk, strings.Join(fields, "\n")); ok && sasEqual(sig, t.get("sig")) {
			matched = true

			break
		}
	}

	if !matched {
		return "", errAuthFailed("Server failed to authenticate the request. " +
			"Make sure the value of Authorization header is formed correctly including the signature.")
	}

	if err := h.checkSASWindow(r, t, f.start, f.expiry); err != nil {
		return "", err
	}

	if t.get("se") == "" {
		return "", errAuthFailed("Server failed to authenticate the request. The SAS has no expiry.")
	}

	if err := h.checkSASWindow(r, t, t.get("st"), t.get("se")); err != nil {
		return "", err
	}

	return t.get("sp"), nil
}

// udkAccountNames lists the account names a user delegation SAS may be signed for: the path account and the
// first host label, which is what the SDK signs for path-style endpoints such as 127.0.0.1.
func udkAccountNames(r *http.Request, account string) []string {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}

	label, _, _ := strings.Cut(host, ".")
	if label == "" || label == account {
		return []string{account}
	}

	return []string{account, label}
}
