BIN := tmsim

.PHONY: build run test clean demo

build:
	go build -o $(BIN) .

run: build
	./$(BIN)

test:
	go test ./...

demo: build
	./$(BIN) -machine anbm -input aabbb
	./$(BIN) -machine parity -input 10110 || true
	./$(BIN) -machine ends01 -input 1101

clean:
	rm -f $(BIN)
