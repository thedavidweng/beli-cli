package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/thedavidweng/beli-cli/internal/auth"
	"github.com/thedavidweng/beli-cli/internal/beli"
)

type CheckResult struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type Report struct {
	Healthy bool          `json:"healthy"`
	Checks  []CheckResult `json:"checks"`
}

// checkSessionFile inspects the session file's presence and permissions.
// It reports whether the check keeps the report healthy and whether the
// file exists and is readable enough to attempt parsing.
func checkSessionFile(sessionPath string) (check CheckResult, healthy, parseable bool) {
	info, err := os.Stat(sessionPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return CheckResult{
			Name:   "session_file",
			Status: "warn",
			Detail: fmt.Sprintf("missing (%s); run `beli auth login`", sessionPath),
		}, false, false
	case err != nil:
		return CheckResult{Name: "session_file", Status: "fail", Detail: err.Error()}, false, false
	}
	perm := info.Mode().Perm()
	if runtime.GOOS != "windows" && perm&0o077 != 0 {
		return CheckResult{
			Name:   "session_permissions",
			Status: "fail",
			Detail: fmt.Sprintf("%s has mode %04o; expected 0600", sessionPath, perm),
		}, false, true
	}
	return CheckResult{
		Name:   "session_file",
		Status: "ok",
		Detail: fmt.Sprintf("%s (mode %04o)", sessionPath, perm),
	}, true, true
}

// checkSessionParse loads and parses the session file.
func checkSessionParse(sessionPath string) (check CheckResult, sess *auth.Session, healthy bool) {
	store := auth.NewStore(sessionPath)
	s, err := store.Load()
	if err != nil {
		return CheckResult{Name: "session_parse", Status: "fail", Detail: err.Error()}, nil, false
	}
	return CheckResult{}, s, true
}

// checkRefreshToken validates the refresh token expiry.
func checkRefreshToken(s *auth.Session) (check CheckResult, healthy bool) {
	if auth.IsExpired(s.RefreshToken, 0) {
		return CheckResult{
			Name:   "refresh_token",
			Status: "fail",
			Detail: "expired; run `beli auth login`",
		}, false
	}
	exp, _ := auth.JWTExpiry(s.RefreshToken)
	return CheckResult{
		Name:   "refresh_token",
		Status: "ok",
		Detail: fmt.Sprintf("valid for %s", time.Until(exp).Round(time.Minute)),
	}, true
}

// checkBitwardenCLI reports whether the optional Bitwarden CLI is installed.
func checkBitwardenCLI() CheckResult {
	if bwPath, err := exec.LookPath("bw"); err == nil {
		return CheckResult{Name: "bitwarden_cli", Status: "ok", Detail: bwPath}
	}
	return CheckResult{Name: "bitwarden_cli", Status: "info", Detail: "not installed (optional)"}
}

// sessionCanAuthenticate reports whether any usable token remains.
func sessionCanAuthenticate(sess *auth.Session) bool {
	return sess != nil && (!auth.IsExpired(sess.AccessToken, 0) || !auth.IsExpired(sess.RefreshToken, 0))
}

// checkBeliAPI verifies the stored tokens against the Beli API.
func checkBeliAPI(ctx context.Context, sess *auth.Session) (check CheckResult, healthy bool) {
	client := beli.NewClient(&beli.ClientOptions{
		AccessToken:  sess.AccessToken,
		RefreshToken: sess.RefreshToken,
	})
	u, err := client.GetLoggedIn(ctx)
	if err != nil {
		return CheckResult{Name: "beli_api", Status: "fail", Detail: err.Error()}, false
	}
	return CheckResult{
		Name:   "beli_api",
		Status: "ok",
		Detail: fmt.Sprintf("authenticated as @%s", u.Username),
	}, true
}

func Run(ctx context.Context, sessionPath string) *Report {
	checks := make([]CheckResult, 0, 5)
	healthy := true

	fileCheck, fileHealthy, parseable := checkSessionFile(sessionPath)
	checks = append(checks, fileCheck)
	if !fileHealthy {
		healthy = false
	}

	var sess *auth.Session
	if parseable {
		parseCheck, s, parseHealthy := checkSessionParse(sessionPath)
		if !parseHealthy {
			healthy = false
			checks = append(checks, parseCheck)
		} else {
			sess = s
			tokenCheck, tokenHealthy := checkRefreshToken(s)
			if !tokenHealthy {
				healthy = false
			}
			checks = append(checks, tokenCheck)
		}
	}

	checks = append(checks, checkBitwardenCLI())

	if sessionCanAuthenticate(sess) {
		apiCheck, apiHealthy := checkBeliAPI(ctx, sess)
		if !apiHealthy {
			healthy = false
		}
		checks = append(checks, apiCheck)
	}

	return &Report{Healthy: healthy, Checks: checks}
}
