//go:build darwin

package reactor

import (
	"fmt"
	"net"
	"syscall"
)

const kqueueTimeout = 100_000_000 // 100ms in nanoseconds

type kqueuePoller struct {
	fd int
}

func newPoller() (poller, error) {
	fd, err := syscall.Kqueue()
	if err != nil {
		return nil, fmt.Errorf("kqueue: %w", err)
	}
	return &kqueuePoller{fd: fd}, nil
}

func (k *kqueuePoller) add(fd int) error {
	if err := syscall.SetNonblock(fd, true); err != nil {
		return fmt.Errorf("set nonblock fd=%d: %w", fd, err)
	}
	kev := syscall.Kevent_t{
		Ident:  uint64(fd),
		Filter: syscall.EVFILT_READ,
		Flags:  syscall.EV_ADD | syscall.EV_ENABLE,
	}
	_, err := syscall.Kevent(k.fd, []syscall.Kevent_t{kev}, nil, nil)
	if err != nil {
		return fmt.Errorf("kevent add fd=%d: %w", fd, err)
	}
	return nil
}

func (k *kqueuePoller) wait(cb func(fd int)) error {
	events := make([]syscall.Kevent_t, 128)
	timeout := syscall.NsecToTimespec(kqueueTimeout)
	n, err := syscall.Kevent(k.fd, nil, events, &timeout)
	if err != nil {
		if err == syscall.EINTR {
			return nil
		}
		return fmt.Errorf("kevent wait: %w", err)
	}
	for i := 0; i < n; i++ {
		cb(int(events[i].Ident))
	}
	return nil
}

func (k *kqueuePoller) close() error {
	return syscall.Close(k.fd)
}

// connFd extracts the raw file descriptor from a net.Conn.
func connFd(conn net.Conn) (int, error) {
	tcpConn, ok := conn.(*net.TCPConn)
	if !ok {
		return 0, fmt.Errorf("connFd: not a TCPConn")
	}
	f, err := tcpConn.File()
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return int(f.Fd()), nil
}
