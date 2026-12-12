//go:build !unix

package optimize

import (
	"errors"
	"os"
)

var errUnsupported = errors.New("pozastavení převodu tento systém neumí")

func lowerPriority(*os.Process, int) error { return nil }
func suspend(*os.Process) error            { return errUnsupported }
func resume(*os.Process) error             { return errUnsupported }
