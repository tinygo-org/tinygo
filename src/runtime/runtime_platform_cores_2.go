//go:build baremetal && !qemu && platformhooks && scheduler.cores && !platform.cores.4 && !platform.cores.8

package runtime

const numCPU = 2
