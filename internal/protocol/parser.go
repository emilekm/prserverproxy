package protocol

import (
	"bytes"
	"fmt"
	"io"
)

func ParseServerInfo(data []byte) (map[string]string, error) {
	properties := make(map[string]string)
	reader := bytes.NewReader(data)

	for {
		firstByte, err := reader.ReadByte()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		if firstByte == 0x00 {
			break
		}

		reader.UnreadByte()

		key, err := readUntilNull(reader)
		if err != nil {
			return nil, fmt.Errorf("error reading key: %w", err)
		}

		value, err := readUntilNull(reader)
		if err != nil {
			return nil, fmt.Errorf("error reading value: %w", err)
		}

		properties[key] = value
	}

	// Remove localip0, localip1, ... entries
	for i := range 10 {
		key := fmt.Sprintf("localip%d", i)
		if _, exists := properties[key]; !exists {
			break
		}
		delete(properties, key)
	}

	return properties, nil
}

func readUntilNull(reader *bytes.Reader) (string, error) {
	var buf bytes.Buffer

	for {
		b, err := reader.ReadByte()
		if err != nil {
			return "", err
		}
		if b == 0x00 {
			break
		}
		buf.WriteByte(b)
	}

	return buf.String(), nil
}
