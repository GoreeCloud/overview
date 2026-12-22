//go:build !(linux || darwin || freebsd)

package history

import (
	"errors"
	"os"
)

func lock(*os.File) error { return errors.New("saved history is not supported on this system yet") }
