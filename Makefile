BINARY := depup
PKG    := ./cmd/depup

.PHONY: build test vet fmt run clean

build:
	go build -o $(BINARY) $(PKG)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

# make run ARGS="https://github.com/spf13/cobra"
run:
	go run $(PKG) $(ARGS)

clean:
	rm -f $(BINARY)
