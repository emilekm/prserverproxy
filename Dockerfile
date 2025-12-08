FROM golang:1.25.4-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY internal internal
COPY cmd cmd
COPY main.go .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o prserverproxy ./cmd/prserverproxy

FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /

COPY --from=builder /app/prserverproxy .

EXPOSE 29910/udp 27900/udp

CMD ["./prserverproxy"]
