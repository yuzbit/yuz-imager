package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"yuzimager/internal/disk"
	"yuzimager/internal/flash"
	"yuzimager/internal/release"
	"yuzimager/internal/windows"
)

// App is what the window talks to. Paths and links never come from the page: an image is named by its id in the
// signed catalog, a local file is picked in the system dialog, and drives are named by the id from the last list.
type App struct {
	ctx context.Context

	mu      sync.Mutex
	catalog *release.Catalog
	src     *Source // what Write writes: the last image prepared, or the local file
	local   *Source // the local file chosen, kept while a catalog image is written
	drives  []disk.Drive
	cancel  context.CancelFunc
	working bool
	hello   sync.Once
	version string // this copy's version, from Started

	loading bool   // the release center is being asked for the list
	failed  string // why the last ask failed, "" if it didn't
}

// Source is the image that will be written.
type Source struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`    // bytes the drive needs
	Windows bool   `json:"windows"` // a Windows installer, copied as files onto FAT32 rather than written as is
	path    string
	sha256  string
	win     *windows.Image
	image   string // the catalog image's id, or "" for a file the user opened
}

// Drive is a drive as the page shows it.
type Drive struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Bus      string `json:"bus"`
	TooSmall bool   `json:"tooSmall"`
}

// Progress is sent to the page as the "progress" event.
type Progress struct {
	Phase string  `json:"phase"` // check, download, hash, write, verify, eject
	Done  int64   `json:"done"`
	Total int64   `json:"total"`
	Rate  float64 `json:"rate"` // bytes per second
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.prefetch()
}

// codes are the errors the page knows how to explain; anything else is shown as a general failure.
var codes = []error{
	release.ErrOffline, release.ErrBadSignature, release.ErrNotFound, release.ErrDownload, release.ErrChecksum,
	disk.ErrUnsupported, disk.ErrGone, disk.ErrChanged, disk.ErrBusy,
	flash.ErrAuth, flash.ErrTooSmall, flash.ErrSourceChanged, flash.ErrVerify,
	windows.ErrVerify, windows.ErrTooLarge, windows.ErrNoWimlib,
	context.Canceled,
}

// code turns an error into the short code sent to the page, logging the details.
func code(op string, err error) error {
	if err == nil {
		return nil
	}
	log.Printf("%s: %v", op, err)
	for _, c := range codes {
		if errors.Is(err, c) {
			if c == context.Canceled {
				return errors.New("cancelled")
			}
			return c
		}
	}
	return errors.New("failed")
}

// begin starts a long task that Cancel can stop; only one runs at a time.
func (a *App) begin() (context.Context, func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.working {
		return nil, nil, errors.New("busy")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.working, a.cancel = true, cancel
	return ctx, func() {
		cancel()
		a.mu.Lock()
		a.working, a.cancel = false, nil
		a.mu.Unlock()
	}, nil
}

// Cancel stops the download, check or write in progress.
func (a *App) Cancel() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
}

func (a *App) reporter(phase string) func(done, total int64) {
	start, startDone := time.Now(), int64(-1)
	return func(done, total int64) {
		if startDone < 0 {
			startDone = done
		}
		rate := 0.0
		if s := time.Since(start).Seconds(); s > 0.3 {
			rate = float64(done-startDone) / s
		}
		runtime.EventsEmit(a.ctx, "progress", Progress{Phase: phase, Done: done, Total: total, Rate: rate})
	}
}

// Update is a newer Yuz Imager, for the link next to the version number.
type Update struct {
	Version string `json:"version"`
	URL     string `json:"url"`
}

// Started is called once by the page with this copy's version (from wails.json) and its language. It tells the
// release center this copy started (once, no periodic messages) and answers whether a newer Yuz Imager exists.
// Any failure just means no link is shown.
func (a *App) Started(version, lang string) *Update {
	a.mu.Lock()
	a.version = version
	a.mu.Unlock()
	a.hello.Do(func() { go release.Hello(a.ctx, version, lang) })
	r, err := release.Update(a.ctx, version)
	if err != nil || r == nil {
		if err != nil {
			log.Printf("update check: %v", err)
		}
		return nil
	}
	return &Update{Version: r.Version, URL: r.File.URL}
}

// Catalog is the list of systems as the page shows it: no links or checksums, only what is needed to choose.
type Catalog struct {
	Systems []System `json:"systems"`
	Offline bool     `json:"offline"` // the last list fetched, shown because the release center can't be reached
}

type System struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Color    string  `json:"color"`
	Icon     string  `json:"icon"`
	Category string  `json:"category"`
	Featured bool    `json:"featured"`
	Soon     bool    `json:"soon"`
	Page     string  `json:"page"`
	Images   []Image `json:"images"`
}

type Image struct {
	ID      string           `json:"id"`
	Title   string           `json:"title"`
	Options []release.Option `json:"options"`
	Size    int64            `json:"size"`
}

// CatalogState is what the page knows about the list of systems: the list known so far (saved from the last start,
// or the newest), whether the release center is being asked right now, and why the last ask failed.
type CatalogState struct {
	Catalog *Catalog `json:"catalog"`
	Loading bool     `json:"loading"`
	Error   string   `json:"error"`
}

func (a *App) catState() CatalogState {
	st := CatalogState{Loading: a.loading, Error: a.failed}
	if a.catalog != nil {
		st.Catalog = view(a.catalog, a.failed != "")
	}
	return st
}

// prefetch shows the list saved from the last start, then asks the release center in the background as soon as the
// app starts, so the network never holds up the window. Each answer reaches the page as the "catalog" event.
func (a *App) prefetch() {
	if c, err := release.CachedCatalog(); err == nil {
		a.catalog = c
	}
	a.Refresh()
}

// Catalog answers at once with what is known now; it never waits for the network.
func (a *App) Catalog() CatalogState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.catState()
}

// Refresh asks the release center for the newest list in the background (the Retry button); it returns at once.
func (a *App) Refresh() {
	a.mu.Lock()
	if a.loading {
		a.mu.Unlock()
		return
	}
	a.loading, a.failed = true, ""
	st := a.catState()
	a.mu.Unlock()
	runtime.EventsEmit(a.ctx, "catalog", st)
	go func() {
		c, err := release.FetchCatalog(a.ctx)
		a.mu.Lock()
		a.loading = false
		if err != nil {
			a.failed = code("catalog", err).Error()
		} else {
			a.catalog = c
		}
		st := a.catState()
		a.mu.Unlock()
		runtime.EventsEmit(a.ctx, "catalog", st)
	}()
}

// view is the list as the page shows it.
func view(c *release.Catalog, offline bool) *Catalog {
	out := &Catalog{Offline: offline}
	for _, s := range c.Systems {
		sys := System{ID: s.ID, Name: s.Name, Color: s.Color, Icon: s.Icon, Category: s.Category, Featured: s.Featured, Soon: s.Soon, Page: s.Page,
			Images: []Image{}} // never null: a system coming later has none
		for _, im := range s.Images {
			sys.Images = append(sys.Images, Image{ID: im.ID, Title: im.Title, Options: im.Options, Size: im.RawSize()})
		}
		out.Systems = append(out.Systems, sys)
	}
	return out
}

// Prepare downloads (or re-checks the cached copy of) a catalog image and makes it the source.
func (a *App) Prepare(id string) (*Source, error) {
	a.mu.Lock()
	c := a.catalog
	a.mu.Unlock()
	if c == nil {
		return nil, errors.New("failed")
	}
	im, ok := c.Find(id)
	if !ok {
		return nil, release.ErrNotFound
	}
	ctx, end, err := a.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	path, sum, err := im.Download(ctx, a.reporter("check"), a.reporter("download"), a.reporter("unpack"))
	if err != nil {
		return nil, code("download", err)
	}
	s := &Source{Name: im.Title, Size: im.RawSize(), path: path, sha256: sum, image: im.ID}
	a.setSource(s)
	return s, nil
}

// ChooseFile lets the user pick a local .img or .iso and hashes it, so the write can be verified against it.
// Returns nil when the dialog is cancelled.
func (a *App) ChooseFile(title string) (*Source, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   title,
		Filters: []runtime.FileFilter{{DisplayName: "Disk image (*.img, *.iso, *.raw)", Pattern: "*.img;*.iso;*.raw"}},
	})
	if err != nil || path == "" {
		return nil, nil
	}
	return a.OpenFile(path)
}

// OpenFile makes an image file the local source: the one chosen in the dialog, or one dropped on the window.
func (a *App) OpenFile(path string) (*Source, error) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return nil, errors.New("bad_file")
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".img", ".iso", ".raw":
	default:
		return nil, errors.New("bad_file")
	}
	ctx, end, err := a.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	sum, err := release.HashFile(ctx, path, a.reporter("hash"))
	if err != nil {
		return nil, code("hash", err)
	}
	s := &Source{Name: filepath.Base(path), Size: fi.Size(), path: path, sha256: sum}
	if strings.EqualFold(filepath.Ext(path), ".iso") {
		// Microsoft's ISO doesn't boot written byte for byte; it gets its own way of writing
		switch im, err := windows.Inspect(ctx, path); {
		case err == nil:
			s.Windows, s.win, s.Size = true, im, im.Size
		case errors.Is(err, windows.ErrTooLarge):
			return nil, code("inspect", err)
		case ctx.Err() != nil:
			return nil, ctx.Err()
		}
	}
	a.mu.Lock()
	a.local, a.src = s, s
	a.mu.Unlock()
	return s, nil
}

// UseLocal makes the local file chosen earlier the one Write writes.
func (a *App) UseLocal() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.local == nil {
		return errors.New("failed")
	}
	a.src = a.local
	return nil
}

func (a *App) setSource(s *Source) {
	a.mu.Lock()
	a.src = s
	a.mu.Unlock()
}

// ClearSource forgets the chosen image.
func (a *App) ClearSource() { a.setSource(nil) }

// Drives lists the drives that can be written to.
// size is the size of the image currently chosen on screen (0 if none), to mark drives that are too small.
func (a *App) Drives(size int64) ([]Drive, error) {
	a.mu.Lock()
	src := a.src
	a.mu.Unlock()
	var avoid []string
	if src != nil {
		avoid = append(avoid, src.path)
	}
	if cache, err := release.CacheDir(); err == nil {
		avoid = append(avoid, cache) // the disk holding downloads is never offered
	}
	l, err := disk.List(a.ctx, avoid...)
	if err != nil {
		return nil, code("drives", err)
	}
	a.mu.Lock()
	a.drives = l
	a.mu.Unlock()
	out := make([]Drive, 0, len(l))
	for _, d := range l {
		out = append(out, Drive{ID: d.ID, Name: d.Name, Size: d.Size, Bus: d.Bus, TooSmall: size > 0 && d.Size < size})
	}
	return out, nil
}

// Written says how writing went.
type Written struct {
	Seconds float64 `json:"seconds"`
	Ejected bool    `json:"ejected"`
}

// Write erases the drive, writes the source, reads it back to verify and ejects it.
func (a *App) Write(id string) (*Written, error) {
	a.mu.Lock()
	src := a.src
	var drv *disk.Drive
	for _, d := range a.drives {
		if d.ID == id {
			d := d
			drv = &d
		}
	}
	a.mu.Unlock()
	if src == nil || drv == nil {
		return nil, errors.New("failed")
	}
	if drv.Size < src.Size {
		return nil, flash.ErrTooSmall
	}
	ctx, end, err := a.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	start := time.Now()
	j := &job{Path: src.path, SHA256: src.sha256, Size: src.Size, Win: src.win, Drive: *drv, Wimlib: wimlib()}
	ejected, err := a.runJob(ctx, j, a.phases())
	if err != nil {
		if !errors.Is(err, flash.ErrAuth) && !errors.Is(err, disk.ErrChanged) && !disk.Exists(context.Background(), *drv) {
			err = disk.ErrGone
		}
		err = code("write", err)
		a.reportFailure(src, *drv, err)
		return nil, err
	}
	return &Written{Seconds: time.Since(start).Seconds(), Ejected: ejected}, nil
}

// phases turns a job's progress into "progress" events, each phase with its own rate.
func (a *App) phases() report {
	byPhase := map[string]func(done, total int64){}
	return func(phase string, done, total int64) {
		r, ok := byPhase[phase]
		if !ok {
			r = a.reporter(phase)
			byPhase[phase] = r
		}
		r(done, total)
	}
}

// report is how a job tells how far it has got: phase is hash, write, verify, format, copy or eject.
type report func(phase string, done, total int64)

// job is one write, with everything needed to do it, so that it can run in this process or, on Windows, in the
// elevated helper the app starts for it (see elevate_windows.go).
type job struct {
	Path   string         `json:"path"`
	SHA256 string         `json:"sha256"`
	Size   int64          `json:"size"`
	Win    *windows.Image `json:"win,omitempty"`
	Drive  disk.Drive     `json:"drive"`
	Wimlib string         `json:"-"` // never taken from the request: the helper finds its own
}

// run writes the job and reports whether the drive could be ejected.
func (j *job) run(ctx context.Context, rep report) (bool, error) {
	if j.Win != nil {
		return j.writeWindows(ctx, rep)
	}
	return j.write(ctx, rep)
}

func (rep report) phase(phase string) flash.Progress {
	return func(done, total int64) { rep(phase, done, total) }
}

// write erases the drive, writes the image, reads it back to verify it and ejects the drive.
func (j *job) write(ctx context.Context, rep report) (bool, error) {
	d := j.Drive
	// the drive must still be the one the user picked, and still not hold the system or the image
	if err := disk.Recheck(ctx, d, j.Path); err != nil {
		return false, err
	}
	in, err := os.Open(j.Path)
	if err != nil {
		return false, err
	}
	defer in.Close()
	if fi, err := in.Stat(); err != nil || fi.Size() != j.Size {
		return false, flash.ErrSourceChanged
	}
	if err := disk.Unmount(ctx, d); err != nil {
		return false, err
	}
	awake := flash.KeepAwake()
	defer awake()
	out, err := flash.Open(ctx, d.Device)
	if err != nil {
		return false, err
	}
	defer out.Close()
	// on a Mac, volumes may have been mounted again while the password prompt was open; on Windows, Open itself
	// keeps every volume locked and dismounted until the drive is closed
	if goruntime.GOOS != "windows" {
		if err := disk.Unmount(ctx, d); err != nil {
			return false, err
		}
	}
	if _, err := flash.Write(ctx, in, out, j.Size, j.SHA256, rep.phase("write")); err != nil {
		return false, err
	}
	if err := flash.Verify(ctx, out, j.Size, j.SHA256, rep.phase("verify")); err != nil {
		return false, err
	}
	out.Close()
	rep("eject", 0, 1)
	if err := disk.Eject(ctx, d); err != nil {
		log.Printf("eject: %v", err) // written and verified; the user can still eject it themselves
		return false, nil
	}
	return true, nil
}

// writeWindows erases the drive as FAT32 and copies the Windows installer onto it, then checks and ejects it.
func (j *job) writeWindows(ctx context.Context, rep report) (bool, error) {
	d := j.Drive
	if err := disk.Recheck(ctx, d, j.Path); err != nil {
		return false, err
	}
	if sum, err := release.HashFile(ctx, j.Path, release.Progress(rep.phase("hash"))); err != nil {
		return false, err
	} else if sum != j.SHA256 {
		return false, flash.ErrSourceChanged
	}
	if err := disk.Unmount(ctx, d); err != nil {
		return false, err
	}
	awake := flash.KeepAwake()
	defer awake()
	if _, err := windows.Write(ctx, j.Path, j.Win, d.ID, j.Wimlib, windows.Progress(rep)); err != nil {
		return false, err
	}
	rep("eject", 0, 1)
	if err := disk.Eject(ctx, d); err != nil {
		log.Printf("eject: %v", err)
		return false, nil
	}
	return true, nil
}

// wimlib is the wimlib-imagex bundled next to the app's executable.
func wimlib() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	name := "wimlib-imagex"
	if goruntime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(filepath.Dir(exe), name)
}

// reportFailure tells the release center that a write failed: the error code, what was being written and how
// large the drive is. Nothing else about the drive or the computer is sent. A write the user cancelled isn't
// reported.
func (a *App) reportFailure(src *Source, d disk.Drive, err error) {
	if err == nil || err.Error() == "cancelled" {
		return
	}
	a.mu.Lock()
	version := a.version
	a.mu.Unlock()
	image, mode := src.image, "raw"
	if image == "" {
		image = "local file"
	}
	if src.win != nil {
		mode = "windows"
	}
	detail := fmt.Sprintf("image: %s\nmode: %s\nimage size: %d\ndrive size: %d\nbus: %s", image, mode, src.Size, d.Size, d.Bus)
	go release.Report(context.Background(), version, "write failed: "+err.Error(), detail)
}
