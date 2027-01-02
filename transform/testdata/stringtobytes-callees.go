package main

const str = "abcdefghijklmnop"

func readByReslicing(b []byte) int {
	sum := 0
	for ; len(b) >= 4; b = b[4:] {
		sum += int(b[0])
	}
	return sum
}

func readInCallee(b []byte) int { return readByReslicing(b) + len(b) }

func fillByReslicing(b []byte) {
	for len(b) > 0 {
		b[0] = 'x'
		b = b[1:]
	}
}

func resliceInCallee() int { return readByReslicing([]byte(str)) }

func resliceInCallChain() int { return readInCallee([]byte(str)) }

func writeInCallee() { fillByReslicing([]byte(str)) }

func main() {}
