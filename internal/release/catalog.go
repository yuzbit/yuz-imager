package release

import (
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// The list of systems is published at the release center under Yuz Imager itself, as the one file of the platform
// CatalogPlatform. The release center gives each platform its newest release, so a release carrying only a new
// list changes what every copy shows without offering a new Yuz Imager. A list release takes its build number
// from the date (yyyymmddNN), far above the app's own (BuildOf), so the two never collide.
const (
	CatalogApp      = Self
	CatalogPlatform = "catalog"
	catalogLimit    = 4 << 20
)

// Catalog is the list of systems the main screen offers.
type Catalog struct {
	Systems []System `json:"systems"`
}

// System is one tile: Ubuntu, Debian, ...
type System struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color,omitempty"`    // brand color for the tile's mark
	Icon     string `json:"icon,omitempty"`     // optional SVG mark
	Category string `json:"category,omitempty"` // nas, desktop, server, virtualization, router, windows
	Featured bool   `json:"featured,omitempty"` // a tile on the main screen; the rest are under More
	Soon     bool   `json:"soon,omitempty"`     // shown as coming later, with no images yet
	// Page is the vendor's own download page for a system whose image can't be offered here (Windows): the user
	// downloads it there and opens it in Yuz Imager. Only https pages on the vendor's domains are kept.
	Page   string  `json:"page,omitempty"`
	Images []Image `json:"images"`
}

// Image is one image of a system. Options are what tells it apart from its siblings (version, edition, arch);
// the screen offers a menu for each option that has more than one value.
type Image struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Options []Option `json:"options,omitempty"`
	File
	// Compression "gzip" or "bzip2" means the file is the image compressed: its sha256 is checked, then it is
	// decompressed.
	// ImageSize is the image's size once decompressed.
	Compression string `json:"compression,omitempty"`
	ImageSize   int64  `json:"imageSize,omitempty"`
}

// RawSize is the size the image takes on the drive.
func (im Image) RawSize() int64 {
	if im.Compression != "" {
		return im.ImageSize
	}
	return im.Size
}

type Option struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// clean drops images that can't be downloaded safely, and systems left with none.
func (c *Catalog) clean() {
	seen := map[string]bool{}
	var systems []System
	for _, s := range c.Systems {
		var images []Image
		for _, im := range s.Images {
			im.SHA256 = strings.ToLower(im.SHA256)
			if im.ID == "" || seen[im.ID] || !im.Valid() || (im.Compression != "" && (!compressions[im.Compression] || im.ImageSize <= 0)) {
				continue
			}
			seen[im.ID] = true
			images = append(images, im)
		}
		if !pageOK(s.Page) {
			s.Page = ""
		}
		if s.Soon || s.Page != "" {
			images = nil // nothing to download from here
		}
		if s.ID != "" && s.Name != "" && (len(images) > 0 || s.Soon || s.Page != "") {
			s.Images = images
			systems = append(systems, s)
		}
	}
	c.Systems = systems
}

// Find returns the image with this id.
func (c *Catalog) Find(id string) (Image, bool) {
	for _, s := range c.Systems {
		for _, im := range s.Images {
			if im.ID == id {
				return im, true
			}
		}
	}
	return Image{}, false
}

// LoadCatalog fetches the newest list. Without a network it falls back to the last list it fetched, which is
// verified again (signature and sha256) before use; offline says so.
func LoadCatalog(ctx context.Context) (c *Catalog, offline bool, err error) {
	c, err = fetchCatalog(ctx)
	if err == nil {
		return c, false, nil
	}
	if cached, cerr := CachedCatalog(); cerr == nil {
		return cached, true, nil
	}
	return nil, false, err
}

// FetchCatalog fetches the newest list from the release center, with no fallback.
func FetchCatalog(ctx context.Context) (*Catalog, error) { return fetchCatalog(ctx) }

func catalogPaths() (signed, data string, err error) {
	d, err := CacheDir()
	if err != nil {
		return "", "", err
	}
	return filepath.Join(d, "catalog.signed.json"), filepath.Join(d, "catalog.json"), nil
}

func fetchCatalog(ctx context.Context) (*Catalog, error) {
	if c, ok := devCatalog(); ok {
		return c, nil
	}
	r, err := Latest(ctx, CatalogApp, CatalogPlatform)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(r.File.URL, "https://dl.yuzbit.com/") || r.File.Size > catalogLimit {
		return nil, ErrBadSignature
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.File.URL, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, ErrOffline
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrDownload, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, catalogLimit+1))
	if err != nil {
		return nil, ErrDownload
	}
	c, err := parseCatalog(data, r.File)
	if err != nil {
		return nil, err
	}
	if sp, dp, err := catalogPaths(); err == nil {
		if b, err := json.Marshal(r.Signed); err == nil && os.MkdirAll(filepath.Dir(sp), 0o755) == nil {
			_ = os.WriteFile(dp, data, 0o644)
			_ = os.WriteFile(sp, b, 0o644)
		}
	}
	return c, nil
}

// CachedCatalog is the last list fetched, read from disk and verified again; it needs no network, so the
// window can show it at once while the newest list loads.
func CachedCatalog() (*Catalog, error) {
	sp, dp, err := catalogPaths()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(sp)
	if err != nil {
		return nil, err
	}
	var s Signed
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	m, err := s.Verify(CatalogApp)
	if err != nil {
		return nil, err
	}
	r, err := m.Pick(CatalogPlatform, s)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(dp)
	if err != nil {
		return nil, err
	}
	return parseCatalog(data, r.File)
}

// parseCatalog accepts the list only when it is exactly the file the signed notes describe.
func parseCatalog(data []byte, f File) (*Catalog, error) {
	sum := sha256.Sum256(data)
	if int64(len(data)) != f.Size || hex.EncodeToString(sum[:]) != strings.ToLower(f.SHA256) {
		return nil, ErrChecksum
	}
	var c Catalog
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&c); err != nil {
		return nil, errors.New("bad catalog")
	}
	c.clean()
	if len(c.Systems) == 0 {
		return nil, ErrNotFound
	}
	return &c, nil
}

var compressions = map[string]bool{"gzip": true, "bzip2": true}

// Download makes sure the image is in the cache, checked, and ready to write; a compressed image is decompressed
// after its download matched. It returns the path and sha256 of what is written to the drive.
func (im Image) Download(ctx context.Context, check, fetch, unpack Progress) (path, sum string, err error) {
	path, err = im.File.Download(ctx, check, fetch)
	if err != nil || im.Compression == "" {
		return path, strings.ToLower(im.SHA256), err
	}
	return decompress(ctx, path, im.Compression, im.ImageSize, unpack)
}

// decompress writes the image next to its download and returns its path and sha256. Its size must match the
// catalog. For gzip only the first stream is the image (OpenWrt adds a signature after it). A finished image is
// hashed again rather than trusted.
func decompress(ctx context.Context, gz, kind string, size int64, progress Progress) (string, string, error) {
	out := strings.TrimSuffix(strings.TrimSuffix(gz, ".gz"), ".bz2")
	if out == gz {
		out = gz + ".img"
	}
	if fi, err := os.Stat(out); err == nil && fi.Size() == size {
		sum, err := HashFile(ctx, out, progress)
		return out, sum, err
	}
	in, err := os.Open(gz)
	if err != nil {
		return "", "", err
	}
	defer in.Close()
	var zr io.Reader
	switch kind {
	case "gzip":
		g, err := gzip.NewReader(in)
		if err != nil {
			return "", "", ErrChecksum
		}
		g.Multistream(false)
		zr = g
	case "bzip2":
		zr = bzip2.NewReader(bufio.NewReaderSize(in, 1<<20))
	default:
		return "", "", ErrChecksum
	}
	part := out + ".part"
	f, err := os.Create(part)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	h := sha256.New()
	w := &counter{w: io.MultiWriter(f, h), total: size, progress: progress}
	n, err := io.Copy(w, &ctxReader{ctx: ctx, r: io.LimitReader(zr, size+1)})
	if err != nil {
		_ = os.Remove(part)
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		return "", "", ErrChecksum
	}
	if n != size {
		_ = os.Remove(part)
		return "", "", ErrChecksum
	}
	if err := f.Sync(); err != nil {
		return "", "", err
	}
	if err := os.Rename(part, out); err != nil {
		return "", "", err
	}
	return out, hex.EncodeToString(h.Sum(nil)), nil
}

// pageOK says whether a download page may be opened: https on a vendor's own domain.
func pageOK(page string) bool {
	u, err := url.Parse(page)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "microsoft.com" || strings.HasSuffix(h, ".microsoft.com")
}
