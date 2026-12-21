package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"yuzimager/internal/flash"
)

// On Windows the app itself runs without administrator rights. Writing a drive needs them, so when the user
// erases a drive the app starts a copy of itself through UAC, the way authopen asks for the password on a Mac:
// that helper does the write and reports its progress over a named pipe that only this user, SYSTEM and
// administrators can open. Declining the UAC prompt is flash.ErrAuth, as cancelling the password prompt is on a Mac.
//
// The helper trusts nothing in the request it can check itself: it lists the drives again and refuses any drive
// that isn't a USB or SD drive the app would offer, and it runs only the wimlib-imagex next to its own executable.

const (
	helperFlag = "--yuz-helper"
	pipePrefix = `\\.\pipe\yuz-imager-`
)

// message is one line on the pipe: progress or the result from the helper, or a cancel from the app.
type message struct {
	Phase   string `json:"phase,omitempty"`
	Done    int64  `json:"done,omitempty"`
	Total   int64  `json:"total,omitempty"`
	Result  bool   `json:"result,omitempty"` // the last message: the job is over
	Ejected bool   `json:"ejected,omitempty"`
	Error   string `json:"error,omitempty"`  // a code from codes, "cancelled" or "failed"
	Detail  string `json:"detail,omitempty"` // the error in full, for the app's log
	Cancel  bool   `json:"cancel,omitempty"`
}

// runJob starts the elevated helper, hands it the job and relays its progress until it is done.
func (a *App) runJob(ctx context.Context, j *job, rep report) (bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	b := make([]byte, 16)
	rand.Read(b)
	name := pipePrefix + hex.EncodeToString(b)
	sid, err := userSID()
	if err != nil {
		return false, err
	}
	l, err := winio.ListenPipe(name, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;" + sid + ")"})
	if err != nil {
		return false, err
	}
	defer l.Close()

	proc, err := elevate(exe, helperFlag+" "+name)
	if err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return false, errors.Join(flash.ErrAuth, err)
		}
		return false, fmt.Errorf("start helper: %w", err)
	}
	defer windows.CloseHandle(proc)
	conn, err := accept(ctx, l, proc)
	if err != nil {
		return false, err
	}
	defer conn.Close()

	enc := json.NewEncoder(conn)
	if err := enc.Encode(j); err != nil {
		return false, err
	}
	stop := context.AfterFunc(ctx, func() { _ = enc.Encode(message{Cancel: true}) })
	defer stop()
	dec := json.NewDecoder(conn)
	for {
		var m message
		if err := dec.Decode(&m); err != nil {
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			return false, fmt.Errorf("helper: %w", err)
		}
		if !m.Result {
			rep(m.Phase, m.Done, m.Total)
			continue
		}
		if m.Error == "" {
			return m.Ejected, nil
		}
		log.Printf("helper: %s", m.Detail)
		return false, decodeError(m.Error)
	}
}

// decodeError turns a code sent by the helper back into the error it stands for.
func decodeError(c string) error {
	if c == "cancelled" {
		return context.Canceled
	}
	for _, e := range codes {
		if e.Error() == c {
			return e
		}
	}
	return errors.New(c)
}

// accept waits for the helper to connect, and makes sure the one connecting is the helper.
func accept(ctx context.Context, l net.Listener, proc windows.Handle) (net.Conn, error) {
	type result struct {
		c   net.Conn
		err error
	}
	got := make(chan result, 1)
	go func() {
		c, err := l.Accept()
		got <- result{c, err}
	}()
	exited := make(chan struct{})
	go func() {
		windows.WaitForSingleObject(proc, windows.INFINITE)
		close(exited)
	}()
	select {
	case r := <-got:
		if r.err != nil {
			return nil, r.err
		}
		want, _ := windows.GetProcessId(proc)
		var pid uint32
		if f, ok := r.c.(interface{ Fd() uintptr }); !ok || windows.GetNamedPipeClientProcessId(windows.Handle(f.Fd()), &pid) != nil || pid != want {
			r.c.Close()
			return nil, fmt.Errorf("pipe client %d is not the helper %d", pid, want)
		}
		return r.c, nil
	case <-exited:
		return nil, errors.New("the helper stopped before connecting")
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(30 * time.Second):
		return nil, errors.New("the helper did not connect")
	}
}

func userSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

var procShellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size      uint32
	mask      uint32
	hwnd      windows.HWND
	verb      *uint16
	file      *uint16
	params    *uint16
	dir       *uint16
	show      int32
	instApp   windows.Handle
	idList    uintptr
	class     *uint16
	keyClass  windows.Handle
	hotKey    uint32
	iconOrMon windows.Handle
	process   windows.Handle
}

// elevate starts exe with args as administrator; Windows shows the UAC prompt first. It returns once the prompt is
// answered: ERROR_CANCELLED if the user declined.
func elevate(exe, args string) (windows.Handle, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const coinitApartment, coinitNoOLE1DDE = 0x2, 0x4
	if err := windows.CoInitializeEx(0, coinitApartment|coinitNoOLE1DDE); err == nil || err == syscall.Errno(1) /* S_FALSE */ {
		defer windows.CoUninitialize()
	}
	const seeNoCloseProcess, seeNoAsync, seeFlagNoUI = 0x40, 0x100, 0x400
	info := shellExecuteInfo{
		mask:   seeNoCloseProcess | seeNoAsync | seeFlagNoUI,
		hwnd:   windows.GetForegroundWindow(), // the prompt belongs to the app's window
		verb:   windows.StringToUTF16Ptr("runas"),
		file:   windows.StringToUTF16Ptr(exe),
		params: windows.StringToUTF16Ptr(args),
		show:   windows.SW_HIDE,
	}
	info.size = uint32(unsafe.Sizeof(info))
	if r, _, err := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		return 0, err
	}
	if info.process == 0 {
		return 0, errors.New("no helper process")
	}
	return info.process, nil
}

// helperMain is the elevated helper: when started with helperFlag, it does one job and the program then exits.
func helperMain() bool {
	if len(os.Args) != 3 || os.Args[1] != helperFlag {
		return false
	}
	logTo("helper.log")
	name := os.Args[2]
	if !strings.HasPrefix(name, pipePrefix) || strings.ContainsAny(name[len(pipePrefix):], `\/`) {
		log.Printf("bad pipe name %q", name)
		return true
	}
	timeout := 10 * time.Second
	conn, err := winio.DialPipe(name, &timeout)
	if err != nil {
		log.Printf("connect: %v", err)
		return true
	}
	defer conn.Close()
	dec := json.NewDecoder(conn)
	var j job
	if err := dec.Decode(&j); err != nil {
		log.Printf("read job: %v", err)
		return true
	}
	j.Wimlib = wimlib()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for {
			var m message
			if err := dec.Decode(&m); err != nil { // the app has gone: stop
				cancel()
				return
			}
			if m.Cancel {
				cancel()
			}
		}
	}()
	var mu sync.Mutex
	enc := json.NewEncoder(conn)
	send := func(m message) {
		mu.Lock()
		defer mu.Unlock()
		_ = enc.Encode(m)
	}
	ejected, err := j.run(ctx, func(phase string, done, total int64) {
		send(message{Phase: phase, Done: done, Total: total})
	})
	m := message{Result: true, Ejected: ejected}
	if err != nil {
		m.Error, m.Detail = code("helper", err).Error(), err.Error()
	}
	send(m)
	return true
}

// startLog sends the app's log to app.log.
func startLog() { logTo("app.log") }

// logTo sends the log to a file in the app's cache folder, since a Windows GUI program has nowhere else to write
// it; a log over a megabyte is started afresh.
func logTo(name string) {
	d, err := os.UserCacheDir()
	if err != nil {
		return
	}
	dir := filepath.Join(d, "Yuz Imager")
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	p := filepath.Join(dir, name)
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(p); err == nil && fi.Size() > 1<<20 {
		flags |= os.O_TRUNC
	}
	if f, err := os.OpenFile(p, flags, 0o644); err == nil {
		log.SetOutput(f)
	}
}
