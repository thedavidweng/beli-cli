package gmaps

import (
	"context"
	"fmt"
	"strings"
)

var DefaultBrowsers = []string{
	"Dia",
	"Google Chrome",
	"Arc",
	"Brave Browser",
	"Microsoft Edge",
	"Chromium",
	"Safari",
}

type BrowserWindow struct {
	PID        int    `json:"pid"`
	WindowID   int    `json:"window_id"`
	AppName    string `json:"app_name"`
	Title      string `json:"title"`
	IsOnScreen bool   `json:"is_on_screen"`
	Bounds     struct {
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	} `json:"bounds"`
}

type BrowserTarget struct {
	AppName  string `json:"app_name"`
	PID      int    `json:"pid"`
	WindowID int    `json:"window_id"`
	Title    string `json:"title"`
}

type listWindowsArgs struct {
	Session string `json:"session"`
	App     string `json:"app,omitempty"`
}

type endSessionArgs struct {
	Session string `json:"session"`
}

type scrollArgs struct {
	ElementToken string `json:"element_token"`
	Direction    string `json:"direction"`
	Amount       int    `json:"amount"`
	By           string `json:"by"`
	Session      string `json:"session"`
}

type windowStateArgs struct {
	PID               int    `json:"pid"`
	WindowID          int    `json:"window_id"`
	Session           string `json:"session"`
	Query             string `json:"query"`
	TreeFormat        string `json:"tree_format"`
	IncludeScreenshot bool   `json:"include_screenshot"`
}

type clickArgs struct {
	ElementToken string `json:"element_token"`
	DeliveryMode string `json:"delivery_mode"`
	Session      string `json:"session"`
}

type hotkeyArgs struct {
	PID          int      `json:"pid"`
	WindowID     int      `json:"window_id"`
	Keys         []string `json:"keys"`
	DeliveryMode string   `json:"delivery_mode"`
	Session      string   `json:"session"`
}

type pressKeyArgs struct {
	PID          int    `json:"pid"`
	WindowID     int    `json:"window_id"`
	Key          string `json:"key"`
	DeliveryMode string `json:"delivery_mode"`
	Session      string `json:"session"`
}

type listWindowsResp struct {
	Windows []BrowserWindow `json:"windows"`
}

type axElement struct {
	Role         string   `json:"role"`
	Label        string   `json:"label"`
	Value        string   `json:"value"`
	Enabled      *bool    `json:"enabled"`
	ElementToken string   `json:"element_token"`
	Frame        *axFrame `json:"frame"`
}

type axFrame struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type windowStateResp struct {
	Elements []axElement `json:"elements"`
}

func DetectBrowser(ctx context.Context, drv Driver, session, preferred string) (*BrowserTarget, error) {
	preferred = strings.TrimSpace(preferred)
	args := listWindowsArgs{Session: session, App: preferred}
	var resp listWindowsResp
	if err := drv.Call(ctx, "list_windows", args, &resp); err != nil {
		return nil, err
	}

	candidates := DefaultBrowsers
	if preferred != "" {
		candidates = []string{preferred}
	}

	var best *BrowserWindow
	bestArea := -1.0
	for _, want := range candidates {
		for i := range resp.Windows {
			w := &resp.Windows[i]
			if !strings.EqualFold(w.AppName, want) || w.PID == 0 || w.WindowID == 0 {
				continue
			}
			if isUtilityWindowTitle(w.Title) {
				continue
			}
			area := w.Bounds.Width * w.Bounds.Height
			if w.IsOnScreen {
				area += 1e9
			}
			if area > bestArea {
				best = w
				bestArea = area
			}
		}
		if best != nil {
			break
		}
	}
	if best == nil {
		if preferred != "" {
			return nil, fmt.Errorf("no open browser window found for %q; open it and sign in to Google Maps first", preferred)
		}
		return nil, fmt.Errorf("no running supported browser window found (%s); open your browser signed in to Google Maps or pass --browser", strings.Join(DefaultBrowsers, ", "))
	}
	return &BrowserTarget{
		AppName:  best.AppName,
		PID:      best.PID,
		WindowID: best.WindowID,
		Title:    best.Title,
	}, nil
}

func isUtilityWindowTitle(title string) bool {
	t := strings.TrimSpace(title)
	if t == "" {
		return true
	}
	lower := strings.ToLower(t)
	return lower == "open" || lower == "save panel accessory view" || lower == "bitwarden"
}

func (u *Uploader) listAppWindows(ctx context.Context) []BrowserWindow {
	var resp listWindowsResp
	args := listWindowsArgs{App: u.Target.AppName, Session: u.Session}
	if err := u.Driver.Call(ctx, "list_windows", args, &resp); err != nil {
		return nil
	}
	return resp.Windows
}

func (u *Uploader) listWindowIDs(ctx context.Context) map[int]bool {
	wins := u.listAppWindows(ctx)
	ids := make(map[int]bool, len(wins))
	for _, w := range wins {
		ids[w.WindowID] = true
	}
	return ids
}

func (u *Uploader) windowState(ctx context.Context, wid int, query string) (*windowStateResp, error) {
	var resp windowStateResp
	args := windowStateArgs{
		PID:               u.Target.PID,
		WindowID:          wid,
		Session:           u.Session,
		Query:             query,
		TreeFormat:        "elements",
		IncludeScreenshot: false,
	}
	err := u.Driver.Call(ctx, "get_window_state", args, &resp)
	return &resp, err
}

func (u *Uploader) clickToken(ctx context.Context, token string) error {
	args := clickArgs{
		ElementToken: token,
		DeliveryMode: "foreground",
		Session:      u.Session,
	}
	return u.Driver.Call(ctx, "click", args, nil)
}

func (u *Uploader) hotkey(ctx context.Context, wid int, keys []string) error {
	args := hotkeyArgs{
		PID:          u.Target.PID,
		WindowID:     wid,
		Keys:         keys,
		DeliveryMode: "foreground",
		Session:      u.Session,
	}
	return u.Driver.Call(ctx, "hotkey", args, nil)
}

func (u *Uploader) pressKey(ctx context.Context, wid int, key string) error {
	args := pressKeyArgs{
		PID:          u.Target.PID,
		WindowID:     wid,
		Key:          key,
		DeliveryMode: "foreground",
		Session:      u.Session,
	}
	return u.Driver.Call(ctx, "press_key", args, nil)
}
