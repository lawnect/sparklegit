BINARY := skg
BUILD_DIR := bin
INSTALL_DIR ?= $(HOME)/.local/bin

-include .env

VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null || echo v0.0.1)
GA_MEASUREMENT_ID ?=
GA_API_SECRET ?=
LDFLAGS ?=

ifneq ($(VERSION),)
override LDFLAGS += -X github.com/papership/sparklegit/internal/ui.AppVersion=$(VERSION)
endif
ifneq ($(GA_MEASUREMENT_ID),)
override LDFLAGS += -X github.com/papership/sparklegit/internal/analytics.DefaultMeasurementID=$(GA_MEASUREMENT_ID)
endif
ifneq ($(GA_API_SECRET),)
override LDFLAGS += -X github.com/papership/sparklegit/internal/analytics.DefaultAPISecret=$(GA_API_SECRET)
endif

.PHONY: build run test vet clean install

build:
	@mkdir -p $(BUILD_DIR)
	go build $(if $(strip $(LDFLAGS)),-ldflags "$(strip $(LDFLAGS))",) -o $(BUILD_DIR)/$(BINARY) ./cmd/sparklegit
	@ln -sf $(BINARY) $(BUILD_DIR)/sparklegit

run: build
	./$(BUILD_DIR)/$(BINARY)

test:
	go test -race ./...
	cd assistant && go test -race ./...

vet:
	go vet ./...
	cd assistant && go vet ./...

install: build
	@mkdir -p $(INSTALL_DIR)
	@install -m 755 $(BUILD_DIR)/$(BINARY) $(INSTALL_DIR)/$(BINARY)
	@ln -sf $(BINARY) $(INSTALL_DIR)/sparklegit
	@echo "Installed $(INSTALL_DIR)/$(BINARY) (and sparklegit symlink)"

clean:
	rm -rf $(BUILD_DIR)
