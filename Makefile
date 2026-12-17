.PHONY: build test
build:
	go build -buildvcs=false -o bin/raftkv ./core
	go build -buildvcs=false -o bin/controller ./controller
	go build -buildvcs=false -o bin/check ./checker/cmd
test: build
	go build -buildvcs=false -tags buggy -o bin/buggy ./core
	go vet ./...
	go test ./...
	python3 tests/failover.py -v
	python3 tests/suite.py
