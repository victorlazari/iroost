package cli

import "os/exec"

// OnPath reports whether a program can be run by its name here.
func OnPath(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil
}
