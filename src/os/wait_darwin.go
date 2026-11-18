package os

// blockUntilWaitable does not wait, because darwin waitid returns for a stopped child.
// Go does the same in os/wait_unimp.go, see https://go.dev/issue/19314.
func (p *Process) blockUntilWaitable() (bool, error) {
	return false, nil
}
