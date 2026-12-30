//go:build unix

package cli

import "syscall"

const (
	nonBlock = syscall.O_NONBLOCK | syscall.O_NOCTTY
	noFollow = syscall.O_NOFOLLOW
)
