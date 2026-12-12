//go:build unix

package optimize

import (
	"os"
	"syscall"
)

// lowerPriority sníží prioritu převodu (nice), ať živé přehrávání dostane CPU přednost.
func lowerPriority(p *os.Process, nice int) error {
	if nice <= 0 {
		return nil
	}
	return syscall.Setpriority(syscall.PRIO_PROCESS, p.Pid, nice)
}

// suspend a resume pozastaví a obnoví běžící převod (mimo noční okno, při
// živém převodu obrazu); rozpracovaný výstup zůstává.
func suspend(p *os.Process) error { return p.Signal(syscall.SIGSTOP) }
func resume(p *os.Process) error  { return p.Signal(syscall.SIGCONT) }
