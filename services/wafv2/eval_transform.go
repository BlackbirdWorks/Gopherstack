package wafv2

import (
	"crypto/md5" //nolint:gosec // MD5 is the documented WAF text transformation, not a security primitive
	"encoding/base64"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/service/wafv2/types"
)

type transformFn func(string) string

// compileTransforms orders transformations by priority and drops NONE.
func compileTransforms(tt []types.TextTransformation) []transformFn {
	sorted := make([]types.TextTransformation, len(tt))
	copy(sorted, tt)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Priority < sorted[j].Priority })

	out := make([]transformFn, 0, len(sorted))

	for _, t := range sorted {
		if fn := transformFor(t.Type); fn != nil {
			out = append(out, fn)
		}
	}

	return out
}

func applyTransforms(fns []transformFn, v string) string {
	for _, fn := range fns {
		v = fn(v)
	}

	return v
}

//nolint:gochecknoglobals,exhaustive // read-only dispatch table; unsupported types map to nil (no-op)
var onceTransforms = sync.OnceValue(func() map[types.TextTransformationType]transformFn {
	return map[types.TextTransformationType]transformFn{
		types.TextTransformationTypeCompressWhiteSpace: compressWhiteSpace,
		types.TextTransformationTypeHtmlEntityDecode:   htmlEntityDecode,
		types.TextTransformationTypeLowercase:          strings.ToLower,
		types.TextTransformationTypeCmdLine:            cmdLine,
		types.TextTransformationTypeUrlDecode:          urlDecode,
		types.TextTransformationTypeBase64Decode:       base64Decode,
		types.TextTransformationTypeHexDecode:          hexDecode,
		types.TextTransformationTypeMd5:                md5Digest,
		types.TextTransformationTypeReplaceComments:    replaceComments,
		types.TextTransformationTypeEscapeSeqDecode:    escapeSeqDecode,
		types.TextTransformationTypeSqlHexDecode:       sqlHexDecode,
		types.TextTransformationTypeCssDecode:          cssDecode,
		types.TextTransformationTypeJsDecode:           jsDecode,
		types.TextTransformationTypeNormalizePath:      normalizePath,
		types.TextTransformationTypeNormalizePathWin: func(s string) string {
			return normalizePath(strings.ReplaceAll(s, `\`, "/"))
		},
		types.TextTransformationTypeRemoveNulls:     func(s string) string { return strings.ReplaceAll(s, "\x00", "") },
		types.TextTransformationTypeReplaceNulls:    func(s string) string { return strings.ReplaceAll(s, "\x00", " ") },
		types.TextTransformationTypeBase64DecodeExt: base64DecodeExt,
		types.TextTransformationTypeUrlDecodeUni:    urlDecodeUni,
		types.TextTransformationTypeUtf8ToUnicode:   utf8ToUnicode,
	}
})

func transformFor(t types.TextTransformationType) transformFn { return onceTransforms()[t] }

func isWhiteSpace(c byte) bool {
	return c == ' ' || c == '\f' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == 0xa0
}

func compressWhiteSpace(s string) string {
	var sb strings.Builder

	prev := false

	for i := range len(s) {
		if isWhiteSpace(s[i]) {
			if !prev {
				sb.WriteByte(' ')
			}

			prev = true

			continue
		}

		prev = false

		sb.WriteByte(s[i])
	}

	return sb.String()
}

func cmdLine(s string) string {
	var sb strings.Builder

	prevSpace := false

	for i := range len(s) {
		c := s[i]

		switch {
		case c == '\\' || c == '"' || c == '\'' || c == '^':
			continue
		case c == ',' || c == ';' || isWhiteSpace(c):
			c = ' '
		case c == '/' || c == '(':
			trimTrailingSpace(&sb)
			prevSpace = false
		}

		if c == ' ' {
			if prevSpace {
				continue
			}

			prevSpace = true
		} else {
			prevSpace = false
		}

		sb.WriteByte(c)
	}

	return strings.ToLower(sb.String())
}

func trimTrailingSpace(sb *strings.Builder) {
	cur := sb.String()
	if strings.HasSuffix(cur, " ") {
		sb.Reset()
		sb.WriteString(strings.TrimRight(cur, " "))
	}
}

const (
	hexLetterBase   = 10
	byteMask        = 0xff
	hexEscapeLen    = 3
	prefixLen       = 2
	fullWidthOffset = 0x20
	nbspByte        = 0xa0
)

func fromHex(a, b byte) (byte, bool) {
	hi, ok1 := hexVal(a)
	lo, ok2 := hexVal(b)

	return hi<<4 | lo, ok1 && ok2
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + hexLetterBase, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + hexLetterBase, true
	}

	return 0, false
}

func urlDecode(s string) string {
	var sb strings.Builder

	for i := 0; i < len(s); {
		out, n := urlDecode1(s, i)
		sb.WriteString(out)

		i += n
	}

	return sb.String()
}

func urlDecodeUni(s string) string {
	var sb strings.Builder

	for i := 0; i < len(s); {
		if s[i] == '%' && i+5 < len(s) && (s[i+1] == 'u' || s[i+1] == 'U') {
			if v, err := strconv.ParseUint(s[i+2:i+6], 16, 16); err == nil {
				sb.WriteByte(unicodeLowByte(rune(v)))

				i += 6

				continue
			}
		}

		out, n := urlDecode1(s, i)
		sb.WriteString(out)

		i += n
	}

	return sb.String()
}

// unicodeLowByte maps a %uHHHH code point to one byte; full-width ASCII (FF01-FF5E) folds to ASCII.
func unicodeLowByte(r rune) byte {
	const fullWidthLo, fullWidthHi = 0xff01, 0xff5e

	if r >= fullWidthLo && r <= fullWidthHi {
		return byte(r&byteMask) + fullWidthOffset
	}

	return byte(r & byteMask)
}

// urlDecode1 decodes the unit at s[i], returning its text and the bytes consumed.
func urlDecode1(s string, i int) (string, int) {
	switch {
	case s[i] == '+':
		return " ", 1
	case s[i] == '%' && i+2 < len(s):
		if b, ok := fromHex(s[i+1], s[i+2]); ok {
			return string([]byte{b}), hexEscapeLen
		}
	}

	return s[i : i+1], 1
}

func base64Decode(s string) string {
	out, err := base64.StdEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		out, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
	}

	if err != nil {
		return s
	}

	return string(out)
}

func base64DecodeExt(s string) string {
	var sb strings.Builder

	for i := range len(s) {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' {
			sb.WriteByte(c)
		}
	}

	out, err := base64.RawStdEncoding.DecodeString(sb.String())
	if err != nil {
		return s
	}

	return string(out)
}

func hexDecode(s string) string {
	if len(s)%2 != 0 {
		return s
	}

	out, err := hex.DecodeString(s)
	if err != nil {
		return s
	}

	return string(out)
}

func md5Digest(s string) string {
	sum := md5.Sum([]byte(s)) //nolint:gosec // documented transformation

	return string(sum[:])
}

func replaceComments(s string) string {
	var sb strings.Builder

	for {
		start := strings.Index(s, "/*")
		if start < 0 {
			sb.WriteString(s)

			break
		}

		sb.WriteString(s[:start])
		sb.WriteByte(' ')

		end := strings.Index(s[start+2:], "*/")
		if end < 0 {
			break
		}

		s = s[start+2+end+2:]
	}

	return sb.String()
}

func simpleEscape(c byte) (byte, bool) {
	switch c {
	case 'a':
		return '\a', true
	case 'b':
		return '\b', true
	case 'f':
		return '\f', true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 't':
		return '\t', true
	case 'v':
		return '\v', true
	case '\\', '?', '\'', '"':
		return c, true
	}

	return 0, false
}

func escapeSeqDecode(s string) string {
	var sb strings.Builder

	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			sb.WriteByte(s[i])

			continue
		}

		n := consumeEscape(s, i+1, &sb)
		i += n
	}

	return sb.String()
}

// consumeEscape decodes the escape starting after a backslash at s[at], returning bytes consumed.
func consumeEscape(s string, at int, sb *strings.Builder) int {
	c := s[at]

	if r, ok := simpleEscape(c); ok {
		sb.WriteByte(r)

		return 1
	}

	if c == 'x' && at+2 < len(s) {
		if b, ok := fromHex(s[at+1], s[at+2]); ok {
			sb.WriteByte(b)

			return hexEscapeLen
		}
	}

	if c >= '0' && c <= '7' {
		end := at

		for end < len(s) && end < at+3 && s[end] >= '0' && s[end] <= '7' {
			end++
		}

		v, _ := strconv.ParseUint(s[at:end], 8, 16)
		sb.WriteByte(byte(v)) //nolint:gosec // octal escape of at most 3 digits

		return end - at
	}

	sb.WriteByte('\\')

	return 0
}

func jsDecode(s string) string {
	var sb strings.Builder

	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+5 < len(s) && s[i+1] == 'u' {
			if v, err := strconv.ParseUint(s[i+2:i+6], 16, 16); err == nil {
				sb.WriteByte(unicodeLowByte(rune(v)))

				i += 5

				continue
			}
		}

		if s[i] != '\\' || i+1 >= len(s) {
			sb.WriteByte(s[i])

			continue
		}

		i += consumeEscape(s, i+1, &sb)
	}

	return sb.String()
}

func cssDecode(s string) string {
	var sb strings.Builder

	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			sb.WriteByte(s[i])

			continue
		}

		end := i + 1

		for end < len(s) && end < i+7 {
			if _, ok := hexVal(s[end]); !ok {
				break
			}

			end++
		}

		if end == i+1 {
			sb.WriteByte(s[i+1])

			i++

			continue
		}

		v, _ := strconv.ParseUint(s[i+1:end], 16, 32)
		sb.WriteByte(unicodeLowByte(rune(v))) //nolint:gosec // parsed with 32-bit width

		if end < len(s) && isWhiteSpace(s[end]) {
			end++
		}

		i = end - 1
	}

	return sb.String()
}

func sqlHexDecode(s string) string {
	var sb strings.Builder

	for i := 0; i < len(s); i++ {
		if s[i] != '0' || i+1 >= len(s) || (s[i+1] != 'x' && s[i+1] != 'X') {
			sb.WriteByte(s[i])

			continue
		}

		j := i + prefixLen
		for j+1 < len(s) {
			b, ok := fromHex(s[j], s[j+1])
			if !ok {
				break
			}

			sb.WriteByte(b)

			j += 2
		}

		if j == i+prefixLen {
			sb.WriteByte(s[i])

			continue
		}

		i = j - 1
	}

	return sb.String()
}

func normalizePath(s string) string {
	if s == "" {
		return s
	}

	abs := strings.HasPrefix(s, "/")
	trailing := strings.HasSuffix(s, "/") || strings.HasSuffix(s, "/.") || strings.HasSuffix(s, "/..")

	var out []string

	for seg := range strings.SplitSeq(s, "/") {
		switch seg {
		case "", ".":
		case "..":
			if len(out) > 0 && out[len(out)-1] != ".." {
				out = out[:len(out)-1]
			} else if !abs {
				out = append(out, seg)
			}
		default:
			out = append(out, seg)
		}
	}

	res := strings.Join(out, "/")
	if abs {
		res = "/" + res
	}

	if trailing && !strings.HasSuffix(res, "/") {
		res += "/"
	}

	return res
}

func namedEntity(name string) (byte, bool) {
	switch name {
	case "quot":
		return '"', true
	case "nbsp":
		return nbspByte, true
	case "lt":
		return '<', true
	case "gt":
		return '>', true
	case "amp":
		return '&', true
	case "apos":
		return '\'', true
	}

	return 0, false
}

func htmlEntityDecode(s string) string {
	var sb strings.Builder

	for i := 0; i < len(s); i++ {
		if s[i] != '&' {
			sb.WriteByte(s[i])

			continue
		}

		semi := strings.IndexByte(s[i:], ';')
		if semi < 0 || semi > 10 {
			sb.WriteByte('&')

			continue
		}

		if b, ok := decodeEntity(s[i+1 : i+semi]); ok {
			sb.WriteByte(b)

			i += semi

			continue
		}

		sb.WriteByte('&')
	}

	return sb.String()
}

func decodeEntity(name string) (byte, bool) {
	if b, ok := namedEntity(name); ok {
		return b, true
	}

	if len(name) < 2 || name[0] != '#' {
		return 0, false
	}

	base, digits := 10, name[1:]
	if digits[0] == 'x' || digits[0] == 'X' {
		base, digits = 16, digits[1:]
	}

	v, err := strconv.ParseUint(digits, base, 32)
	if err != nil {
		return 0, false
	}

	return byte(v & byteMask), true
}

func utf8ToUnicode(s string) string {
	var sb strings.Builder

	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError || n == 1 {
			sb.WriteByte(s[i])

			i++

			continue
		}

		sb.WriteString("%u")
		sb.WriteString(strings.ToUpper(leftPad4(strconv.FormatInt(int64(r), 16))))

		i += n
	}

	return sb.String()
}

func leftPad4(h string) string {
	for len(h) < 4 {
		h = "0" + h
	}

	return h
}
