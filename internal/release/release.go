// Package release talks to the release center (up.yuzbit.com). Nothing it returns is used before the release notes'
// ed25519 signature checks out, and a file only counts when its size and sha256 match what was signed.
package release

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

// Self is this app's own ID at the release center. Desktop, the platform this build is published under, is set per
// system in desktop_*.go: one universal DMG for Intel and Apple silicon Macs, one zip per Windows architecture.
const Self = "yuz-imager"

// The release center's address and its signing public key (the key every Yuzbit app trusts).
var (
	server    = "https://up.yuzbit.com"
	publicKey = "Q78fRO50Ei63pOnjixkw1XsEx3rEa5EaR6/afNyfh70="
	key       = mustKey(publicKey)
)

func mustKey(s string) ed25519.PublicKey {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize {
		panic("bad release key")
	}
	return b
}

// Error codes the UI translates.
var (
	ErrOffline      = errors.New("offline")
	ErrBadSignature = errors.New("bad_signature")
	ErrNotFound     = errors.New("not_found")
	ErrDownload     = errors.New("download")
	ErrChecksum     = errors.New("checksum")
)

// Signed is what the release center returns: the original release notes and their signature.
type Signed struct {
	Manifest  string `json:"manifest"`
	Signature string `json:"signature"`
	KeyID     string `json:"keyId"`
}

type Manifest struct {
	App         string `json:"app"`
	Channel     string `json:"channel"`
	Version     string `json:"version"`
	Build       int64  `json:"build"`
	PublishedAt string `json:"publishedAt"`
	Files       []File `json:"files"`
}

// File is one downloadable file: from the signed release notes, or from an entry of the signed catalog.
type File struct {
	Platform string `json:"platform,omitempty"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

// Valid says whether a file can be downloaded safely: an https link, a known size and sha256, and a plain name.
func (f File) Valid() bool {
	return strings.HasPrefix(f.URL, "https://") && f.Size > 0 && len(f.SHA256) == 64 && safeName(f.Name)
}

// Release is a verified release and the file of the asked-for platform.
type Release struct {
	Version string `json:"version"`
	Build   int64  `json:"build"`
	File    File   `json:"file"`
	Signed  Signed `json:"-"`
}

// Verify checks the signature, then parses the release notes and checks they belong to app.
// If the signature is wrong the content is not looked at.
func (s Signed) Verify(app string) (Manifest, error) {
	var m Manifest
	sig, err := base64.StdEncoding.DecodeString(s.Signature)
	if err != nil || !ed25519.Verify(key, []byte(s.Manifest), sig) {
		return m, ErrBadSignature
	}
	if err := json.Unmarshal([]byte(s.Manifest), &m); err != nil || m.App != app {
		return m, ErrBadSignature
	}
	return m, nil
}

// Pick finds the platform's file in verified release notes.
func (m Manifest) Pick(platform string, s Signed) (*Release, error) {
	for _, f := range m.Files {
		if f.Platform == platform && f.Valid() {
			f.SHA256 = strings.ToLower(f.SHA256)
			return &Release{Version: m.Version, Build: m.Build, File: f, Signed: s}, nil
		}
	}
	return nil, ErrNotFound
}

// client has no overall timeout (an image takes minutes); connecting gives up after 8 seconds, so an unreachable
// server is reported quickly, and a download that stops receiving is ended by stall.
var client = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSHandshakeTimeout:   8 * time.Second,
	ResponseHeaderTimeout: 15 * time.Second,
	IdleConnTimeout:       90 * time.Second,
	ForceAttemptHTTP2:     true,
}}

// Latest asks for the newest stable release of app on platform. Only the platform is sent, nothing about this computer.
func Latest(ctx context.Context, app, platform string) (*Release, error) {
	return latest(ctx, app, url.Values{"platform": {platform}})
}

func latest(ctx context.Context, app string, q url.Values) (*Release, error) {
	platform := q.Get("platform")
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server+"/v1/"+app+"/stable?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, ErrOffline
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrOffline, res.StatusCode)
	}
	var s Signed
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&s); err != nil {
		return nil, ErrBadSignature
	}
	m, err := s.Verify(app)
	if err != nil {
		return nil, err
	}
	return m.Pick(platform, s)
}

// Update looks for a Yuz Imager newer than this copy's version. It returns nil when this copy is the newest (or
// there is no release yet). The download link must be on dl.yuzbit.com. The check carries this copy's version
// and the random device id, which is how the release center counts the versions in use.
func Update(ctx context.Context, version string) (*Release, error) {
	build := BuildOf(version)
	q := url.Values{"platform": {Desktop}, "version": {version}, "build": {fmt.Sprint(build)}}
	if d := Device(); d != "" {
		q.Set("device", d)
	}
	r, err := latest(ctx, Self, q)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if r.Build <= build || !strings.HasPrefix(r.File.URL, "https://dl.yuzbit.com/") {
		return nil, nil
	}
	return r, nil
}

// BuildOf turns a version like 1.2.3 into its build number, 1002003.
func BuildOf(version string) int64 {
	var a, b, c int64
	if n, _ := fmt.Sscanf(version, "%d.%d.%d", &a, &b, &c); n != 3 {
		return 0
	}
	return a*1000000 + b*1000 + c
}

// safeName accepts a plain file name, so a name from the notes or the catalog can't point outside the cache.
func safeName(n string) bool {
	return n != "" && n == filepath.Base(n) && n != "." && n != ".." && !strings.ContainsAny(n, `/\`)
}
