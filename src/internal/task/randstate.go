package task

// RandState is the state of the runtime fast random number generators. Each
// core or thread has its own copy.
type RandState struct {
	X64 uint64
	X32 uint32
}
