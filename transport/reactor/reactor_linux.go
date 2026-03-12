//go:build linux

package reactor

import (
	"fmt"
	"net"
	"syscall"
)

const epollWaitTimeout = 100 // milliseconds

type epollPoller struct {
	fd int
}

func newPoller() (poller, error) {
	fd, err := syscall.EpollCreate1(0)
	if err != nil {
		return nil, fmt.Errorf("epoll_create1: %w", err)
	}
	return &epollPoller{fd: fd}, nil
}

func (e *epollPoller) add(fd int) error {
	// Set fd non-blocking.
	if err := syscall.SetNonblock(fd, true); err != nil {
		return fmt.Errorf("set nonblock fd=%d: %w", fd, err)
	}
	event := &syscall.EpollEvent{
		Events: syscall.EPOLLIN | syscall.EPOLLET,
		Fd:     int32(fd),
	}
	return syscall.EpollCtl(e.fd, syscall.EPOLL_CTL_ADD, fd, event)
}

func (e *epollPoller) wait(cb func(fd int)) error {
	events := make([]syscall.EpollEvent, 128)
	n, err := syscall.EpollWait(e.fd, events, epollWaitTimeout)
	if err != nil {
		if err == syscall.EINTR {
			return nil
		}
		return fmt.Errorf("epoll_wait: %w", err)
	}
	for i := 0; i < n; i++ {
		cb(int(events[i].Fd))
	}
	return nil
}

func (e *epollPoller) close() error {
	return syscall.Close(e.fd)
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
	fd := int(f.Fd())
	// File() duplicates the fd; the original conn fd is fd-1 via dup.
	// We get the real fd by using the duplicated fd and syscall.Dup.
	// Actually File() already gives us a usable fd — but it sets the
	// original conn to blocking. Use the dup'd fd for epoll registration.
	return fd, nil
}
