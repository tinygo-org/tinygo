package stacksize

import "testing"

func boundedNode(name string, frame uint64) *CallNode {
	return &CallNode{
		Names:         []string{name},
		FrameSize:     frame,
		FrameSizeType: Bounded,
	}
}

func TestStackSizeNonReentrant(t *testing.T) {
	t.Run("panic cycle via serial driver", func(t *testing.T) {
		worker := boundedNode("main.worker", 16)
		nilPanic := boundedNode("runtime.nilPanic", 8)
		printPanic := boundedNode("runtime.printRuntimePanic", 32)
		printPanic.NonReentrant = true
		putchar := boundedNode("runtime.putchar", 24)
		writeByte := boundedNode("machine.WriteByte", 40)

		worker.Children = []*CallNode{nilPanic}
		nilPanic.Children = []*CallNode{printPanic}
		printPanic.Children = []*CallNode{putchar}
		putchar.Children = []*CallNode{writeByte}
		writeByte.Children = []*CallNode{nilPanic}

		// worker(16) -> nilPanic(8) -> printPanic(32) -> putchar(24) ->
		// writeByte(40) -> nilPanic(8) -> printPanic traps(32) = 160.
		size, sizeType, failedAt := worker.StackSize()
		if sizeType != Bounded {
			t.Fatalf("got %s (%v), want bounded", sizeType, failedAt)
		}
		if want := uint64(16 + 8 + 32 + 24 + 40 + 8 + 32); size != want {
			t.Fatalf("got stack size %d, want %d", size, want)
		}
	})

	t.Run("println caller counts both normal and panic putchar frames", func(t *testing.T) {
		worker := boundedNode("main.worker", 16)
		putchar := boundedNode("runtime.putchar", 24)
		writeByte := boundedNode("machine.WriteByte", 40)
		nilPanic := boundedNode("runtime.nilPanic", 8)
		printPanic := boundedNode("runtime.printRuntimePanic", 32)
		printPanic.NonReentrant = true

		worker.Children = []*CallNode{putchar}
		putchar.Children = []*CallNode{writeByte}
		writeByte.Children = []*CallNode{nilPanic}
		nilPanic.Children = []*CallNode{printPanic}
		printPanic.Children = []*CallNode{putchar}

		// worker(16) -> putchar(24) -> writeByte(40) -> nilPanic(8) ->
		// printPanic(32) -> putchar(24) -> writeByte(40) -> nilPanic(8) ->
		// printPanic traps(32) = 224.
		size, sizeType, failedAt := worker.StackSize()
		if sizeType != Bounded {
			t.Fatalf("got %s (%v), want bounded", sizeType, failedAt)
		}
		if want := uint64(16 + 24 + 40 + 8 + 32 + 24 + 40 + 8 + 32); size != want {
			t.Fatalf("got stack size %d, want %d", size, want)
		}
	})

	t.Run("distinct non-reentrant functions share re-entry guard", func(t *testing.T) {
		worker := boundedNode("main.worker", 16)
		printPanic := boundedNode("runtime.printRuntimePanic", 32)
		printPanic.NonReentrant = true
		putchar := boundedNode("runtime.putchar", 24)
		deadlock := boundedNode("runtime.deadlock", 8)
		fatal := boundedNode("runtime.runtimeFatal", 20)
		fatal.NonReentrant = true

		worker.Children = []*CallNode{printPanic}
		printPanic.Children = []*CallNode{putchar}
		putchar.Children = []*CallNode{deadlock}
		deadlock.Children = []*CallNode{fatal}
		fatal.Children = []*CallNode{putchar}

		// worker(16) -> printPanic(32) -> putchar(24) -> deadlock(8) ->
		// fatal traps(20) = 100.
		size, sizeType, failedAt := worker.StackSize()
		if sizeType != Bounded {
			t.Fatalf("got %s (%v), want bounded", sizeType, failedAt)
		}
		if want := uint64(16 + 32 + 24 + 8 + 20); size != want {
			t.Fatalf("got stack size %d, want %d", size, want)
		}

		// Querying a NonReentrant node directly also stays bounded.
		directSize, directType, directFailed := printPanic.StackSize()
		if directType != Bounded {
			t.Fatalf("direct got %s (%v), want bounded", directType, directFailed)
		}
		if want := uint64(32 + 24 + 8 + 20); directSize != want {
			t.Fatalf("direct got stack size %d, want %d", directSize, want)
		}
	})

	t.Run("real recursion inside non-reentrant subgraph is still reported", func(t *testing.T) {
		worker := boundedNode("main.worker", 16)
		printPanic := boundedNode("runtime.printRuntimePanic", 32)
		printPanic.NonReentrant = true
		claim := boundedNode("machine.claimEasyDMA", 24)
		check := boundedNode("machine.checkCompletions", 20)

		worker.Children = []*CallNode{printPanic}
		printPanic.Children = []*CallNode{claim}
		claim.Children = []*CallNode{check}
		check.Children = []*CallNode{claim}

		_, sizeType, failedAt := worker.StackSize()
		if sizeType != Recursive {
			t.Fatalf("got %s (%v), want recursive", sizeType, failedAt)
		}
		if failedAt != claim {
			t.Fatalf("got failedAt %v, want %v", failedAt, claim)
		}
	})
}

func TestThumbBLTarget(t *testing.T) {
	tests := []struct {
		hw1, hw2 uint16
		pc       uint64
		target   uint64
		ok       bool
	}{
		{0xf7ff, 0xffef, 0x100020e2, 0x100020c4, true}, // bl backwards
		{0xf7ff, 0xffd8, 0x10002110, 0x100020c4, true}, // bl backwards
		{0xf000, 0xf802, 0x1000, 0x1008, true},         // bl forwards
		{0xf000, 0xb802, 0x1000, 0, false},             // b.w
		{0xb580, 0xaf00, 0x1000, 0, false},             // push, add
	}
	for _, tc := range tests {
		target, ok := thumbBLTarget(tc.hw1, tc.hw2, tc.pc)
		if ok != tc.ok || target != tc.target {
			t.Errorf("thumbBLTarget(%#04x, %#04x, %#x) = %#x, %v, want %#x, %v", tc.hw1, tc.hw2, tc.pc, target, ok, tc.target, tc.ok)
		}
	}
}

func TestHasThumbSelfCall(t *testing.T) {
	// push {r7, lr}; bl <self>; pop {r7, pc}
	code := []byte{0x80, 0xb5, 0xff, 0xf7, 0xfd, 0xff, 0x80, 0xbd}
	if !hasThumbSelfCall(code, 0x1000) {
		t.Error("self call not found")
	}
	// push {r7, lr}; bl <self+8>; pop {r7, pc}
	code = []byte{0x80, 0xb5, 0x00, 0xf0, 0x02, 0xf8, 0x80, 0xbd}
	if hasThumbSelfCall(code, 0x1000) {
		t.Error("call to another function reported as a self call")
	}
}
