.PHONY: build install test clean

build:
	go build -o netwire .

install:
	go install .

test:
	go test ./...

clean:
	rm -f netwire
