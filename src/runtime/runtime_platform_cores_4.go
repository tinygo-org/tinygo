//go:build baremetal && !qemu && platformhooks && scheduler.cores && platform.cores.4

package runtime

const numCPU = 4
