.PHONY: build clean test run

BINARY_NAME=prserverproxy
BUILD_DIR=./bin
CMD_DIR=./cmd/prserverproxy

build:
	GOOS=linux GOARCH=amd64 go build -o $(BUILD_DIR)/$(BINARY_NAME) $(CMD_DIR)

clean:
	rm -rf $(BUILD_DIR)
	go clean

test:
	go test -v ./...

run:
	go run $(CMD_DIR)
