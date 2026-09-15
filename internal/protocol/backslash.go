package protocol

import "strings"

// SplitTopic splits a message into its topic and payload, following the
// `\topic\\payload` framing used by configuration/playerlist/playerdata/
// addwhitelist messages.
func SplitTopic(data string) (topic, payload string) {
	parts := strings.SplitN(data, `\\`, 2)
	topic = strings.Trim(parts[0], `\`)
	if len(parts) == 2 {
		payload = parts[1]
	}
	return topic, payload
}

// SplitFields splits a backslash-delimited payload into its positional
// fields, e.g. `port\ip\license\config` -> ["port","ip","license","config"].
func SplitFields(payload string) []string {
	return strings.Split(payload, `\`)
}
