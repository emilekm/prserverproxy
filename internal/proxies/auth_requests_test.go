package proxies

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// buildAuthPacket assembles a GameSpy-style \auth\ packet in the exact shape
// authPacketRe expects, matching the decoded (post-XOR) format described in
// dataflow.md. Not a literal packet capture, but structurally identical to
// what the game server sends.
func buildAuthPacket(pid, ch, resp, ip, skey string) string {
	return `\auth\\pid\` + pid + `\ch\` + ch + `\resp\` + resp + `\ip\` + ip + `\skey\` + skey + `\reqproof\1\`
}

func TestParseAuthRequest(t *testing.T) {
	resp := strings.Repeat("a", 32) + strings.Repeat("b", 8) + strings.Repeat("c", 32) // 72 hex chars

	data := buildAuthPacket("0", "challengevalue", resp, "-1728053248", "12345")

	r, err := parseAuthRequest(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if r.Ch != "challengevalue" {
		t.Errorf("Ch = %q, want %q", r.Ch, "challengevalue")
	}
	if r.Resp != resp {
		t.Errorf("Resp = %q, want %q", r.Resp, resp)
	}
	if r.IP != "-1728053248" {
		t.Errorf("IP = %q, want %q", r.IP, "-1728053248")
	}
	if r.SKey != "12345" {
		t.Errorf("SKey = %q, want %q", r.SKey, "12345")
	}

	wantKeyHash := strings.Repeat("a", 32)
	wantClientToken := strings.Repeat("b", 8)
	wantValidationToken := strings.Repeat("c", 32)

	if r.Response.KeyHash != wantKeyHash {
		t.Errorf("KeyHash = %q, want %q", r.Response.KeyHash, wantKeyHash)
	}
	if r.Response.ClientToken != wantClientToken {
		t.Errorf("ClientToken = %q, want %q", r.Response.ClientToken, wantClientToken)
	}
	if r.Response.ValidationToken != wantValidationToken {
		t.Errorf("ValidationToken = %q, want %q", r.Response.ValidationToken, wantValidationToken)
	}
}

func TestParseAuthRequestMalformedPacket(t *testing.T) {
	_, err := parseAuthRequest(`\notauth\garbage\`)
	if !errors.Is(err, errAuthPacketNotParsed) {
		t.Fatalf("err = %v, want errAuthPackerNotParsed", err)
	}
}

func TestParseAuthRequestInvalidClientResponse(t *testing.T) {
	data := buildAuthPacket("0", "ch", "not-72-hex-chars", "1", "1")

	r, err := parseAuthRequest(data)
	if !errors.Is(err, errClientResponseNotParsed) {
		t.Fatalf("err = %v, want errClientResponseNotParsed", err)
	}
	// Fields parsed before the response-format check should still be populated.
	if r.Ch != "ch" || r.IP != "1" || r.SKey != "1" {
		t.Errorf("partial request not populated as expected: %+v", r)
	}
}

func TestRequestsPoolDedup(t *testing.T) {
	pool := newRequestsPool(50*time.Millisecond, 16)

	if pool.checkAndAdd("key1") {
		t.Fatal("first checkAndAdd should not report duplicate")
	}
	if !pool.checkAndAdd("key1") {
		t.Fatal("second checkAndAdd for same key should report duplicate")
	}

	time.Sleep(60 * time.Millisecond)
	pool.cleanup()

	if pool.checkAndAdd("key1") {
		t.Fatal("checkAndAdd after cleanup of expired entry should not report duplicate")
	}
}
