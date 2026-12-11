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

func parseJWTClaims(token string) (*jwtClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("invalid jwt format")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("decode jwt payload: %w", err)
	}
	var claims jwtClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, fmt.Errorf("unmarshal jwt claims: %w", err)
	}
	return &claims, nil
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
