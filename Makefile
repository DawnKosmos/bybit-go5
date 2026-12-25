.PHONY: submodule-init submodule-update submodule-status

# Path to the Bybit docs submodule
SUBMODULE_PATH := libs/bybit-docs
DOCS_ROOT := $(SUBMODULE_PATH)/docs/v5
GENERATE_GROUPS ?= order,market

# Initialize the submodule (first-time clone or after fresh checkout)
submodule-init:
	git submodule update --init --recursive $(SUBMODULE_PATH)

# Update the submodule to the latest upstream commit on its tracked branch
# After running this, commit the updated pointer in the superproject:
#   git add $(SUBMODULE_PATH) && git commit -m "chore: update submodule"
submodule-update:
	git submodule sync -- $(SUBMODULE_PATH)
	git submodule update --init --remote $(SUBMODULE_PATH)

# Show current submodule revision(s)
submodule-status:
	git submodule status --recursive

.PHONY: generate check regen

# Generate code from docs into models/ and client_*.go files
generate:
	go run ./cmd/bybitgen --docs-root=$(DOCS_ROOT) --out-models=models --out-client=. --groups=$(GENERATE_GROUPS)

# Offline checks; credentialed testnet tests are opt-in
check:
	go vet ./...
	go build ./...
	go test ./...

# Update docs, regenerate, and run checks
regen: submodule-update generate check

.PHONY: testnet
# Requires testnet credentials and explicit order prices/quantity in the environment.
testnet:
	BYBIT_TESTNET=1 go test -run '^TestTestnetOrderLifecycle$$' -count=1 -timeout=2m .
