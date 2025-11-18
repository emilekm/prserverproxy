package protocol

func XorGameSpy(data []byte) []byte {
	key := []byte("gamespy")
	out := make([]byte, len(data))

	for i := range len(data) {
		out[i] = data[i] ^ key[i%7]
	}

	return out
}

func XorGameSpyString(s string) string {
	return string(XorGameSpy([]byte(s)))
}
