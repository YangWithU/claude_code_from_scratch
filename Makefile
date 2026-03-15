.PHONY: build run clean

BINARY_NAME="cc_from_scratch"
BUILD_DIR="bin"

build:
	mkdir -p bin
	go build -o $(BUILD_DIR)/$(BINARY_NAME)

run:build
	./bin/$(BINARY_NAME)

clean:
	rm -rf bin
