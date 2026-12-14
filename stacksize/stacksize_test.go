package stacksize

import "testing"

func TestRecursesOnce(t *testing.T) {
	// fatal calls print, print calls fatal again. caller calls print directly.
	fatal := &CallNode{Names: []string{"fatal"}, FrameSize: 16, FrameSizeType: Bounded, recursesOnce: true}
	print := &CallNode{Names: []string{"print"}, FrameSize: 8, FrameSizeType: Bounded}
	write := &CallNode{Names: []string{"write"}, FrameSize: 4, FrameSizeType: Bounded}
	caller := &CallNode{Names: []string{"caller"}, FrameSize: 32, FrameSizeType: Bounded}
	fatal.Children = []*CallNode{print}
	print.Children = []*CallNode{write}
	write.Children = []*CallNode{fatal}
	caller.Children = []*CallNode{print}

	for _, tc := range []struct {
		node *CallNode
		want uint64
	}{
		{fatal, 2 * (16 + 8 + 4)},
		{caller, 32 + 8 + 4 + 2*(16+8+4)},
		{write, 4 + 2*(16+8+4)},
	} {
		size, sizeType, _ := tc.node.StackSize()
		if sizeType != Bounded || size != tc.want {
			t.Errorf("%s: got %d (%s), want %d", tc.node, size, sizeType, tc.want)
		}
	}
}

func TestRecursesOnceShared(t *testing.T) {
	// panicAt and fatal both call print, and write calls both of them again.
	panicAt := &CallNode{Names: []string{"panicAt"}, FrameSize: 16, FrameSizeType: Bounded, recursesOnce: true}
	fatal := &CallNode{Names: []string{"fatal"}, FrameSize: 12, FrameSizeType: Bounded, recursesOnce: true}
	print := &CallNode{Names: []string{"print"}, FrameSize: 8, FrameSizeType: Bounded}
	write := &CallNode{Names: []string{"write"}, FrameSize: 4, FrameSizeType: Bounded}
	panicAt.Children = []*CallNode{print}
	fatal.Children = []*CallNode{print}
	print.Children = []*CallNode{write}
	write.Children = []*CallNode{panicAt, fatal}

	for _, tc := range []struct {
		node *CallNode
		want uint64
	}{
		{panicAt, (16 + 8 + 4) + (16 + 8 + 4)},
		{fatal, (12 + 8 + 4) + (16 + 8 + 4)},
	} {
		size, sizeType, _ := tc.node.StackSize()
		if sizeType != Bounded || size != tc.want {
			t.Errorf("%s: got %d (%s), want %d", tc.node, size, sizeType, tc.want)
		}
	}
}
