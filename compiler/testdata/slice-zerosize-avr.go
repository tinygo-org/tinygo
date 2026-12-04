package main

func sliceFull(a *[65536]struct{}) []struct{} {
	return a[:]
}

func sliceOffset(a *[65536]struct{}) []struct{} {
	return a[1:]
}

func sliceLimit(a *[65536]struct{}) []struct{} {
	return a[:65535:65535]
}
