package stele

import "syscall"

// terminalAttributesRequest is the ioctl that reads terminal attributes.
const terminalAttributesRequest = syscall.TIOCGETA
