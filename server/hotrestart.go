package server

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	strconv "strconv"
)

// envFDPrefix is the environment variable prefix used to pass inherited fds to the child process.
// Format: CORERPC_FD_<KEY>=<fd_number>
// KEY is the service name for binary protocol, and <name>_HTTP for HTTP.
const envFDPrefix = "CORERPC_FD_"

// inheritedListener checks whether an fd was passed via environment variable for the given key.
// If found, it reconstructs a net.Listener from the fd and returns it.
// Returns nil if no fd is inherited for this key.
func inheritedListener(key string) (net.Listener, error) {
	envKey := envFDPrefix + key
	val := os.Getenv(envKey)
	if val == "" {
		return nil, nil
	}
	fdNum, err := strconv.Atoi(val)
	if err != nil {
		return nil, fmt.Errorf("hotrestart: invalid fd value %q for %s: %w", val, envKey, err)
	}
	f := os.NewFile(uintptr(fdNum), "inherited-listener-"+key)
	if f == nil {
		return nil, fmt.Errorf("hotrestart: os.NewFile returned nil for fd %d", fdNum)
	}
	ln, err := net.FileListener(f)
	f.Close() // FileListener dups the fd; close our copy
	if err != nil {
		return nil, fmt.Errorf("hotrestart: net.FileListener for %s: %w", key, err)
	}
	return ln, nil
}

// forkChild starts a copy of the current process, passing the provided listeners
// as inherited file descriptors. The child receives fd numbers via environment variables.
//
// listeners is a map from env key (e.g. "HelloService", "HelloService_HTTP") to net.Listener.
//
// Note: reactor transport is not supported for hot restart because epoll/kqueue fds
// cannot be meaningfully inherited across exec. Use goroutine or pool transport instead.
func forkChild(listeners map[string]net.Listener) error {
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("hotrestart: os.Executable: %w", err)
	}

	// Collect *os.File handles; ExtraFiles are numbered starting at fd 3.
	var extraFiles []*os.File
	envPairs := make([]string, 0, len(listeners))

	for key, ln := range listeners {
		var f *os.File
		switch l := ln.(type) {
		case *net.TCPListener:
			f, err = l.File()
		case interface{ File() (*os.File, error) }:
			f, err = l.File()
		default:
			return fmt.Errorf("hotrestart: listener for %q does not support File()", key)
		}
		if err != nil {
			return fmt.Errorf("hotrestart: extract fd for %q: %w", key, err)
		}
		// ExtraFiles[i] becomes fd 3+i in the child.
		fdNum := 3 + len(extraFiles)
		extraFiles = append(extraFiles, f)
		envPairs = append(envPairs, fmt.Sprintf("%s%s=%d", envFDPrefix, key, fdNum))
	}

	cmd := exec.Command(execPath, os.Args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	cmd.ExtraFiles = extraFiles

	// Inherit current env and append fd mappings.
	cmd.Env = append(os.Environ(), envPairs...)

	if err := cmd.Start(); err != nil {
		// Close all extracted file handles on failure.
		for _, f := range extraFiles {
			f.Close()
		}
		return fmt.Errorf("hotrestart: start child: %w", err)
	}

	// Close extracted file handles in the parent (child has its own dups).
	for _, f := range extraFiles {
		f.Close()
	}

	return nil
}
