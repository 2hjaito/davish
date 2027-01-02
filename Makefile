.PHONY: dev web-image web-run build check lint test test-integration frontend-install sshd-up sshd-down sshd-keys bench

FRONTEND := frontend
COMPOSE  := docker compose -f test/sshd/compose.yml

dev:
	wails dev

build:
	wails build

# Davish in a browser on this computer, from a container (ADR 0061).
web-image:
	docker build -f build/docker/Dockerfile -t davish-web:dev .

web-run:
	docker run --rm -p 127.0.0.1:8787:8787 -v davish-data:/data davish-web:dev

# Start time and idle memory of the built app; run `make build` first.
bench:
	./scripts/bench.sh

frontend-install:
	cd $(FRONTEND) && npm ci

lint:
	go vet ./...
	golangci-lint run
	cd $(FRONTEND) && npm run check && npm run lint

test:
	go test -race ./...
	cd $(FRONTEND) && npm run test

check: lint test

# One package at a time: the conn tests restart the shared sshd container,
# which would drop the connections of packages running alongside.
test-integration:
	go test -race -p 1 -tags=integration ./...

# Test keys are not committed; generate a throwaway pair on first use.
sshd-keys:
	@test -f test/sshd/keys/client_ed25519 || { \
		mkdir -p test/sshd/keys && \
		ssh-keygen -q -t ed25519 -N '' -C davish-test-client -f test/sshd/keys/client_ed25519 && \
		ssh-keygen -q -t ed25519 -N '' -C davish-test-host -f test/sshd/keys/host_ed25519; }

sshd-up: sshd-keys
	$(COMPOSE) up -d --build --wait

sshd-down:
	$(COMPOSE) down
