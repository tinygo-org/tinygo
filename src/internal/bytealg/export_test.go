package bytealg

func CountByte32[T []byte | string](value T, c byte) int {
	return countByte32(value, c)
}

func CountByte64[T []byte | string](value T, c byte) int {
	return countByte64(value, c)
}

func CountByteScalar[T []byte | string](value T, c byte) int {
	return countByteScalar(value, c)
}
