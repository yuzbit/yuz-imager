package flash

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// Open asks macOS for read-write access to a raw drive node through authopen, which shows the system's own
// password prompt and hands back an open file descriptor. Nothing in this program runs as root.
func Open(ctx context.Context, device string) (*os.File, error) {
	if !strings.HasPrefix(device, "/dev/rdisk") {
		return nil, fmt.Errorf("not a raw disk: %s", device)
	}
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, err
	}
	ours := os.NewFile(uintptr(fds[0]), "authopen-parent")
	theirs := os.NewFile(uintptr(fds[1]), "authopen-child")
	defer ours.Close()

	cmd := exec.CommandContext(ctx, "/usr/libexec/authopen", "-stdoutpipe", "-o", fmt.Sprint(os.O_RDWR), device)
	cmd.Stdout = theirs
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		theirs.Close()
		return nil, err
	}
	theirs.Close()
	if err := cmd.Wait(); err != nil {
		// cancelled at the password prompt, or not allowed
		return nil, errors.Join(ErrAuth, fmt.Errorf("%v %s", err, strings.TrimSpace(stderr.String())))
	}
	// authopen has sent the descriptor before exiting; it waits in the socket
	f, err := receive(int(ours.Fd()))
	if err != nil {
		return nil, errors.Join(ErrAuth, err)
	}
	return f, nil
}

// receive reads one file descriptor passed over a unix socket.
func receive(sock int) (*os.File, error) {
	buf := make([]byte, 64)
	oob := make([]byte, syscall.CmsgSpace(4))
	_, oobn, _, _, err := syscall.Recvmsg(sock, buf, oob, 0)
	if err != nil {
		return nil, err
	}
	msgs, err := syscall.ParseSocketControlMessage(oob[:oobn])
	if err != nil {
		return nil, err
	}
	for _, m := range msgs {
		fds, err := syscall.ParseUnixRights(&m)
		if err == nil && len(fds) > 0 {
			for _, extra := range fds[1:] {
				syscall.Close(extra)
			}
			// a received descriptor is inherited by child processes unless marked; a drive held open by a
			// child (such as caffeinate) can't be ejected
			syscall.CloseOnExec(fds[0])
			return os.NewFile(uintptr(fds[0]), "drive"), nil
		}
	}
	return nil, errors.New("authopen sent no file descriptor")
}

// KeepAwake stops the computer from sleeping until the returned function is called.
func KeepAwake() func() {
	cmd := exec.Command("/usr/bin/caffeinate", "-i", "-w", fmt.Sprint(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return func() {}
	}
	return func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }
}
