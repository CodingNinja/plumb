.PHONY: build test lint
CC := clang

build: lint
	@echo building
	$(CC) main.c

test:
	-go test ./...

lint test2: build
	golangci-lint run

%.o: %.c
	$(CC) -c $<

clean:
	rm -rf out

test:
	echo again
