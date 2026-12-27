package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Session struct {
	UserID       string    `json:"user_id,omitempty"`
	Username     string    `json:"username,omitempty"`
	AccessToken  string    `json:"access_token,omitempty"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Store struct {
	Path string
}

func DefaultSessionPath() (string, error) {
	if env := strings.TrimSpace(os.Getenv("BELI_SESSION_FILE")); env != "" {
		return env, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "beli", "session.json"), nil
}

func NewStore(path string) *Store {
	return &Store{Path: path}
}

func (s *Store) Load() (*Session, error) {
	data, err := os.ReadFile(s.Path)
	if err != nil {
		return nil, err
	}
	var sess Session
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, fmt.Errorf("parse session file: %w", err)
	}
	return &sess, nil
}

func (s *Store) Save(sess *Session) error {
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create session dir: %w", err)
	}
	sess.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write session temp file: %w", err)
	}
	if err := os.Rename(tmp, s.Path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit session file: %w", err)
	}
	return nil
}

func (s *Store) Delete() error {
	err := os.Remove(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

type jwtClaims struct {
	Exp    int64  `json:"exp"`
	UserID string `json:"user_id"`
}

func skipJSONSpace(data []byte, i int) int {
	for i < len(data) {
		switch data[i] {
		case ' ', '\t', '\n', '\r':
			i++
		default:
			return i
		}
	}
	return i
}

func scanSimpleJSONString(data []byte, i int) (start, end, next int, ok bool) {
	if i >= len(data) || data[i] != '"' {
		return 0, 0, 0, false
	}
	start = i + 1
	for j := start; j < len(data); j++ {
		c := data[j]
		if c == '"' {
			return start, j, j + 1, true
		}
		if c == '\\' || c < 0x20 || c >= 0x80 {
			return 0, 0, 0, false
		}
	}
	return 0, 0, 0, false
}

func bytesEqualString(data []byte, s string) bool {
	if len(data) != len(s) {
		return false
	}
	for i, c := range data {
		if c != s[i] {
			return false
		}
	}
	return true
}

func bytesEqualFoldASCII(data []byte, s string) bool {
	if len(data) != len(s) {
		return false
	}
	for i, c := range data {
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != s[i] {
			return false
		}
	}
	return true
}

func consumeJSONLiteral(data []byte, i int, literal string) (int, bool) {
	if len(data)-i < len(literal) {
		return 0, false
	}
	for j := 0; j < len(literal); j++ {
		if data[i+j] != literal[j] {
			return 0, false
		}
	}
	return i + len(literal), true
}

func scanJSONNumber(data []byte, i int) (int, bool) {
	if i < len(data) && data[i] == '-' {
		i++
	}
	if i >= len(data) {
		return 0, false
	}
	if data[i] == '0' {
		i++
	} else {
		if data[i] < '1' || data[i] > '9' {
			return 0, false
		}
		for i < len(data) && '0' <= data[i] && data[i] <= '9' {
			i++
		}
	}
	if i < len(data) && data[i] == '.' {
		i++
		if i >= len(data) || data[i] < '0' || data[i] > '9' {
			return 0, false
		}
		for i < len(data) && '0' <= data[i] && data[i] <= '9' {
			i++
		}
	}
	if i < len(data) && (data[i] == 'e' || data[i] == 'E') {
		i++
		if i < len(data) && (data[i] == '+' || data[i] == '-') {
			i++
		}
		if i >= len(data) || data[i] < '0' || data[i] > '9' {
			return 0, false
		}
		for i < len(data) && '0' <= data[i] && data[i] <= '9' {
			i++
		}
	}
	return i, true
}

func skipSimpleJSONValue(data []byte, i int) (int, bool) {
	i = skipJSONSpace(data, i)
	if i >= len(data) {
		return 0, false
	}
	switch c := data[i]; {
	case c == '"':
		_, _, next, ok := scanSimpleJSONString(data, i)
		return next, ok
	case c == 't':
		return consumeJSONLiteral(data, i, "true")
	case c == 'f':
		return consumeJSONLiteral(data, i, "false")
	case c == 'n':
		return consumeJSONLiteral(data, i, "null")
	case c == '-' || ('0' <= c && c <= '9'):
		return scanJSONNumber(data, i)
	}
	return 0, false
}

func parseSimpleJSONInt64(data []byte, i int) (value int64, next int, ok bool) {
	negative := false
	if i < len(data) && data[i] == '-' {
		negative = true
		i++
	}
	if i >= len(data) || data[i] < '0' || data[i] > '9' {
		return 0, 0, false
	}
	limit := uint64(1<<63 - 1)
	if negative {
		limit = 1 << 63
	}
	var magnitude uint64
	if data[i] == '0' {
		i++
	} else {
		for i < len(data) && '0' <= data[i] && data[i] <= '9' {
			digit := uint64(data[i] - '0')
			if magnitude > (limit-digit)/10 {
				return 0, 0, false
			}
			magnitude = magnitude*10 + digit
			i++
		}
	}
	if i < len(data) && (data[i] == '.' || data[i] == 'e' || data[i] == 'E') {
		return 0, 0, false
	}
	if negative {
		if magnitude == 1<<63 {
			return int64(-1 << 63), i, true
		}
		return -int64(magnitude), i, true
	}
	return int64(magnitude), i, true
}

// parseSimpleJWTClaims is deliberately conservative: false means use
// encoding/json, so its accepted subset cannot change malformed-input behavior.
func parseSimpleJWTClaims(data []byte) (jwtClaims, bool) {
	var claims jwtClaims
	i := skipJSONSpace(data, 0)
	if i >= len(data) || data[i] != '{' {
		return jwtClaims{}, false
	}
	i++
	i = skipJSONSpace(data, i)
	if i < len(data) && data[i] == '}' {
		end := skipJSONSpace(data, i+1)
		return claims, end == len(data)
	}
	for {
		i = skipJSONSpace(data, i)
		keyStart, keyEnd, next, ok := scanSimpleJSONString(data, i)
		if !ok {
			return jwtClaims{}, false
		}
		key := data[keyStart:keyEnd]
		i = skipJSONSpace(data, next)
		if i >= len(data) || data[i] != ':' {
			return jwtClaims{}, false
		}
		i = skipJSONSpace(data, i+1)
		switch {
		case bytesEqualString(key, "exp"):
			if end, isNull := consumeJSONLiteral(data, i, "null"); isNull {
				i = end
			} else {
				value, valueEnd, valid := parseSimpleJSONInt64(data, i)
				if !valid {
					return jwtClaims{}, false
				}
				claims.Exp = value
				i = valueEnd
			}
		case bytesEqualString(key, "user_id"):
			if end, isNull := consumeJSONLiteral(data, i, "null"); isNull {
				i = end
			} else {
				valueStart, valueEnd, valueNext, valid := scanSimpleJSONString(data, i)
				if !valid {
					return jwtClaims{}, false
				}
				claims.UserID = string(data[valueStart:valueEnd])
				i = valueNext
			}
		case bytesEqualFoldASCII(key, "exp") || bytesEqualFoldASCII(key, "user_id"):
			return jwtClaims{}, false
		default:
			var valid bool
			i, valid = skipSimpleJSONValue(data, i)
			if !valid {
				return jwtClaims{}, false
			}
		}
		i = skipJSONSpace(data, i)
		if i < len(data) && data[i] == ',' {
			i++
			continue
		}
		if i < len(data) && data[i] == '}' {
			end := skipJSONSpace(data, i+1)
			return claims, end == len(data)
		}
		return jwtClaims{}, false
	}
}

func parseJWTClaims(token string) (jwtClaims, error) {
	firstDot := strings.IndexByte(token, '.')
	if firstDot < 0 {
		return jwtClaims{}, errors.New("invalid jwt format")
	}
	secondRel := strings.IndexByte(token[firstDot+1:], '.')
	if secondRel < 0 {
		return jwtClaims{}, errors.New("invalid jwt format")
	}
	secondDot := firstDot + 1 + secondRel
	if strings.Contains(token[secondDot+1:], ".") {
		return jwtClaims{}, errors.New("invalid jwt format")
	}

	encoded := token[firstDot+1 : secondDot]
	decodedLen := base64.RawURLEncoding.DecodedLen(len(encoded))
	var payloadStack [512]byte
	var payload []byte
	if decodedLen <= len(payloadStack) {
		payload = payloadStack[:decodedLen]
	} else {
		payload = make([]byte, decodedLen)
	}
	n, err := base64.RawURLEncoding.Decode(payload, []byte(encoded))
	if err != nil {
		return jwtClaims{}, fmt.Errorf("decode jwt payload: %w", err)
	}
	payload = payload[:n]
	if claims, ok := parseSimpleJWTClaims(payload); ok {
		return claims, nil
	}
	payloadCopy := append([]byte(nil), payload...)
	var claims jwtClaims
	if err := json.Unmarshal(payloadCopy, &claims); err != nil {
		return jwtClaims{}, fmt.Errorf("unmarshal jwt claims: %w", err)
	}
	return claims, nil
}

func JWTExpiry(token string) (time.Time, error) {
	claims, err := parseJWTClaims(token)
	if err != nil {
		return time.Time{}, err
	}
	if claims.Exp == 0 {
		return time.Time{}, errors.New("jwt missing exp claim")
	}
	return time.Unix(claims.Exp, 0).UTC(), nil
}

func JWTUserID(token string) (string, error) {
	claims, err := parseJWTClaims(token)
	if err != nil {
		return "", err
	}
	return claims.UserID, nil
}

func IsExpired(token string, skew time.Duration) bool {
	if strings.TrimSpace(token) == "" {
		return true
	}
	exp, err := JWTExpiry(token)
	if err != nil {
		return true
	}
	return !time.Now().Add(skew).Before(exp)
}

type BitwardenCredentials struct {
	ItemID   string
	ItemName string
	Username string
	Password string
}

var runBWCommand = func(ctx context.Context, sessionKey string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "bw", args...)
	cmd.Env = os.Environ()
	if strings.TrimSpace(sessionKey) != "" {
		cmd.Env = append(cmd.Env, "BW_SESSION="+sessionKey)
	}
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return nil, fmt.Errorf("bw %s failed: %s", strings.Join(args, " "), strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("bw %s failed: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

type bwItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Login *struct {
		Username string `json:"username"`
		Password string `json:"password"`
	} `json:"login"`
}

func LoadFromBitwarden(ctx context.Context, itemQuery, sessionKey string) (*BitwardenCredentials, error) {
	q := strings.TrimSpace(itemQuery)
	if q == "" {
		return nil, errors.New("bitwarden item name or id is required")
	}
	if strings.TrimSpace(sessionKey) == "" {
		sessionKey = strings.TrimSpace(os.Getenv("BW_SESSION"))
	}
	out, err := runBWCommand(ctx, sessionKey, "get", "item", q)
	if err != nil {
		return nil, err
	}
	var item bwItem
	if err := json.Unmarshal(out, &item); err != nil {
		return nil, fmt.Errorf("parse bw item json: %w", err)
	}
	if item.Login == nil || strings.TrimSpace(item.Login.Username) == "" || item.Login.Password == "" {
		return nil, fmt.Errorf("bitwarden item %q is missing login username or password", item.Name)
	}
	return &BitwardenCredentials{
		ItemID:   item.ID,
		ItemName: item.Name,
		Username: strings.TrimSpace(item.Login.Username),
		Password: item.Login.Password,
	}, nil
}
