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

func Run(ctx context.Context, sessionPath string) *Report {
	checks := make([]CheckResult, 0, 5)
	healthy := true

	info, err := os.Stat(sessionPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		healthy = false
		checks = append(checks, CheckResult{
			Name:   "session_file",
			Status: "warn",
			Detail: fmt.Sprintf("missing (%s); run `beli auth login`", sessionPath),
		})
	case err != nil:
		healthy = false
		checks = append(checks, CheckResult{Name: "session_file", Status: "fail", Detail: err.Error()})
	default:
		perm := info.Mode().Perm()
		if runtime.GOOS != "windows" && perm&0o077 != 0 {
			healthy = false
			checks = append(checks, CheckResult{
				Name:   "session_permissions",
				Status: "fail",
				Detail: fmt.Sprintf("%s has mode %04o; expected 0600", sessionPath, perm),
			})
		} else {
			checks = append(checks, CheckResult{
				Name:   "session_file",
				Status: "ok",
				Detail: fmt.Sprintf("%s (mode %04o)", sessionPath, perm),
			})
		}
	}

	var sess *auth.Session
	if err == nil {
		store := auth.NewStore(sessionPath)
		s, loadErr := store.Load()
		if loadErr != nil {
			healthy = false
			checks = append(checks, CheckResult{Name: "session_parse", Status: "fail", Detail: loadErr.Error()})
		} else {
			sess = s
			if auth.IsExpired(s.RefreshToken, 0) {
				healthy = false
				checks = append(checks, CheckResult{
					Name:   "refresh_token",
					Status: "fail",
					Detail: "expired; run `beli auth login`",
				})
			} else {
				exp, _ := auth.JWTExpiry(s.RefreshToken)
				checks = append(checks, CheckResult{
					Name:   "refresh_token",
					Status: "ok",
					Detail: fmt.Sprintf("valid for %s", time.Until(exp).Round(time.Minute)),
				})
			}
		}
	}

	if bwPath, err := exec.LookPath("bw"); err == nil {
		checks = append(checks, CheckResult{Name: "bitwarden_cli", Status: "ok", Detail: bwPath})
	} else {
		checks = append(checks, CheckResult{Name: "bitwarden_cli", Status: "info", Detail: "not installed (optional)"})
	}

	if sess != nil && (!auth.IsExpired(sess.AccessToken, 0) || !auth.IsExpired(sess.RefreshToken, 0)) {
		client := beli.NewClient(&beli.ClientOptions{
			AccessToken:  sess.AccessToken,
			RefreshToken: sess.RefreshToken,
		})
		u, apiErr := client.GetLoggedIn(ctx)
		if apiErr != nil {
			healthy = false
			checks = append(checks, CheckResult{Name: "beli_api", Status: "fail", Detail: apiErr.Error()})
		} else {
			checks = append(checks, CheckResult{
				Name:   "beli_api",
				Status: "ok",
				Detail: fmt.Sprintf("authenticated as @%s", u.Username),
			})
		}
	}

	return &Report{Healthy: healthy, Checks: checks}
}
