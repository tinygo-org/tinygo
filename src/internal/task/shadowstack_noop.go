//go:build !tinygo.shadowstack

package task

type shadowData struct{}

func (sd *shadowData) swap() {
}
