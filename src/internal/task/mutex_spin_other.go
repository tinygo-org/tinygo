//go:build !tinygo.unicore && (!scheduler.threads || (!amd64 && !arm64))

package task

func (m *Mutex) spinLock() bool {
	return false
}
