package protocol

import (
	"reflect"
	"testing"
)

func TestSplitTopic(t *testing.T) {
	tests := []struct {
		name        string
		data        string
		wantTopic   string
		wantPayload string
	}{
		{
			name:        "topic with payload",
			data:        `\configuration\\29900\1.2.3.4\licensekey\{}`,
			wantTopic:   "configuration",
			wantPayload: `29900\1.2.3.4\licensekey\{}`,
		},
		{
			name:      "topic without payload",
			data:      `\disc\`,
			wantTopic: "disc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			topic, payload := SplitTopic(tt.data)
			if topic != tt.wantTopic {
				t.Errorf("topic = %q, want %q", topic, tt.wantTopic)
			}
			if payload != tt.wantPayload {
				t.Errorf("payload = %q, want %q", payload, tt.wantPayload)
			}
		})
	}
}

func TestSplitFields(t *testing.T) {
	got := SplitFields(`29900\1.2.3.4\licensekey\{}`)
	want := []string{"29900", "1.2.3.4", "licensekey", "{}"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("SplitFields = %v, want %v", got, want)
	}
}
