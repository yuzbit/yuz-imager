package release

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The release center counts which versions are in use and how many copies run, from a random device id.
// Nothing else about the computer is sent beyond what About lists.

var (
	deviceOnce sync.Once
	device     string
)

// Device is this computer's random id for the release center, made once and kept in Application Support.
func Device() string {
	deviceOnce.Do(func() {
		d, err := os.UserConfigDir()
		if err != nil {
			return
		}
		path := filepath.Join(d, "Yuz Imager", "device-id")
		if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) == 32 {
			device = strings.TrimSpace(string(b))
			return
		}
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return
		}
		id := hex.EncodeToString(b)
		if os.MkdirAll(filepath.Dir(path), 0o755) == nil && os.WriteFile(path, []byte(id+"\n"), 0o644) == nil {
			device = id
		}
	})
	return device
}

// About is what a hello says besides the device id.
type About struct {
	Event    string `json:"event"` // always start here
	Device   string `json:"device"`
	Version  string `json:"version"`
	Build    int64  `json:"build"`
	Platform string `json:"platform"`
	Channel  string `json:"channel"`
	Lang     string `json:"lang,omitempty"`
	Timezone string `json:"timezone,omitempty"`
	OS       string `json:"os,omitempty"`
}

// Hello says once that this copy started; there are no periodic "still running" messages. If the release
// center can't be reached it tries a few more times, a minute apart, then gives up quietly.
func Hello(ctx context.Context, version, lang string) {
	if Device() == "" || BuildOf(version) == 0 {
		return
	}
	a := About{Event: "start", Device: Device(), Version: version, Build: BuildOf(version), Platform: Desktop,
		Channel: "stable", Lang: lang, Timezone: timezone(), OS: osVersion()}
	for try := 0; try < 5; try++ {
		if _, err := say(ctx, a); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

func say(ctx context.Context, a About) (time.Duration, error) {
	body, _ := json.Marshal(a)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server+"/v1/"+Self+"/hello", bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("hello: status %d", res.StatusCode)
	}
	var r struct {
		Every int `json:"every"`
	}
	_ = json.NewDecoder(res.Body).Decode(&r)
	return time.Duration(r.Every) * time.Second, nil
}

// Report sends one error report to the release center's feedback list, where the same message is counted as one
// problem. It is tried once: a report that can't be sent is dropped.
func Report(ctx context.Context, version, message, detail string) {
	if Device() == "" || BuildOf(version) == 0 {
		return
	}
	body, _ := json.Marshal(map[string]any{
		"kind": "error", "message": message, "detail": detail, "device": Device(),
		"version": version, "build": BuildOf(version), "platform": Desktop, "userAgent": "Yuz Imager " + version + "; " + osVersion(),
	})
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server+"/v1/"+Self+"/feedback", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if res, err := client.Do(req); err == nil {
		res.Body.Close()
	}
}
