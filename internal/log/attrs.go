package log

import "log/slog"

func GSPort(port int) slog.Attr {
	return slog.Int("gsport", port)
}

func Error(err error) slog.Attr {
	return slog.String("error", err.Error())
}

func URL(url string) slog.Attr {
	return slog.String("url", url)
}

func Status(status int) slog.Attr {
	return slog.Int("status", status)
}

func Payload(payload string) slog.Attr {
	return slog.String("payload", payload)
}

func From(from string) slog.Attr {
	return slog.String("from", from)
}

func Data(data string) slog.Attr {
	return slog.String("data", data)
}

func Decoded(decoded string) slog.Attr {
	return slog.String("decoded", decoded)
}

func Info(info string) slog.Attr {
	return slog.String("info", info)
}
