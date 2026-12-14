BINARY := skg
BUILD_DIR := bin
INSTALL_DIR ?= $(HOME)/.local/bin

.PHONY: build run test vet clean install

build:
	@mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BINARY) ./cmd/sparklegit
	@ln -sf $(BINARY) $(BUILD_DIR)/sparklegit

run: build
	./$(BUILD_DIR)/$(BINARY)

test:
	go test -race ./...

vet:
	go vet ./...

install: build
	@mkdir -p $(INSTALL_DIR)
	@install -m 755 $(BUILD_DIR)/$(BINARY) $(INSTALL_DIR)/$(BINARY)
	@ln -sf $(BINARY) $(INSTALL_DIR)/sparklegit
	@echo "Installed $(INSTALL_DIR)/$(BINARY) (and sparklegit symlink)"

clean:
	rm -rf $(BUILD_DIR)
