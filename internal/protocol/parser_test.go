package protocol

import "testing"

// buildPropertiesBlob builds a synthetic binary properties packet body in the
// null-delimited key/value format ParseServerInfo expects, terminated by a
// single 0x00 byte. Not a literal packet capture, but structurally identical
// to what a type 0x03 server info packet carries after the 5-byte header.
func buildPropertiesBlob(pairs ...string) []byte {
	if len(pairs)%2 != 0 {
		panic("buildPropertiesBlob requires an even number of key/value strings")
	}

	var out []byte
	for _, s := range pairs {
		out = append(out, []byte(s)...)
		out = append(out, 0x00)
	}
	out = append(out, 0x00)
	return out
}

func TestParseServerInfo(t *testing.T) {
	data := buildPropertiesBlob(
		"hostname", "Test Server",
		"numplayers", "12",
		"localip0", "10.0.0.5",
	)

	properties, err := ParseServerInfo(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := properties["hostname"]; got != "Test Server" {
		t.Errorf("hostname = %q, want %q", got, "Test Server")
	}
	if got := properties["numplayers"]; got != "12" {
		t.Errorf("numplayers = %q, want %q", got, "12")
	}
	if _, exists := properties["localip0"]; exists {
		t.Errorf("localip0 should have been stripped from properties, got: %v", properties)
	}
}

func TestParseServerInfoStripsMultipleLocalIPs(t *testing.T) {
	data := buildPropertiesBlob(
		"hostname", "Test Server",
		"localip0", "10.0.0.5",
		"localip1", "10.0.0.6",
	)

	properties, err := ParseServerInfo(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, exists := properties["localip0"]; exists {
		t.Errorf("localip0 should have been stripped, got: %v", properties)
	}
	if _, exists := properties["localip1"]; exists {
		t.Errorf("localip1 should have been stripped, got: %v", properties)
	}
}
