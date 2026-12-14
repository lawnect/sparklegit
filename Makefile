BINARY := sparklegit
BUILD_DIR := bin

.PHONY: build run test vet clean install

build:
	@mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BINARY) ./cmd/sparklegit

run: build
	./$(BUILD_DIR)/$(BINARY)

test:
	go test -v ./...

vet:
	go vet ./...

install:
	go install ./cmd/sparklegit

clean:
	rm -rf $(BUILD_DIR)
