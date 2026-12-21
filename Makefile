.PHONY: build test vet fmt clean
build:
	go build -trimpath -o chronicle .
test:
	go test -race -v ./...
vet:
	go vet ./...
fmt:
	gofmt -w *.go
clean:
	rm -f chronicle
