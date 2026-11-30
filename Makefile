# The commands with a pipe must fail, when any command in the pipe fails.
SHELL := /bin/bash
.SHELLFLAGS := -o pipefail -c

# Packages and flags passed to `go test` by the `test` target. For example:
# make test TESTFLAGS='-run TestExecAllocs -count=1 -v'
PKGS ?= ./...
TESTFLAGS ?=

# Which benchmarks the `bench` target runs, how many times, and the file it
# writes (over the old one). To compare before and after a change:
# make bench BENCH_FILE=old.txt
# (change the code)
# make bench BENCH_FILE=new.txt
# benchstat old.txt new.txt
BENCH ?= Compare
BENCH_COUNT ?= 6
BENCH_FILE ?= compare.txt

.PHONY: default all fmt lint test bench clean

default: all

all: fmt test

fmt:
	$(info ******************** formatting the sources ********************)
	goimports -w .

lint:
	$(info ******************** running lint tools ********************)
	@command -v golangci-lint >/dev/null || { \
		echo 'golangci-lint is missing, see https://golangci-lint.run/welcome/install/'; exit 1; }
	golangci-lint run $(PKGS)

# The tests run twice: the race detector makes the code slower and may change
# what is allocated, so the tests, which count allocations, must also pass
# without it.
test: clean lint
	$(info ******************** running tests ********************)
	go test -failfast $(TESTFLAGS) -coverprofile=coverage.out $(PKGS)
	go test -failfast -race $(TESTFLAGS) $(PKGS)
	# go tool cover -html=coverage.out

bench:
	$(info ******************** running benchmarks ********************)
	go test -run XXX -bench '$(BENCH)' -count $(BENCH_COUNT) . | tee '$(BENCH_FILE)'

# Does not remove the files written by bench: they are kept for comparing.
clean:
	$(info ************* cleaning artefacts from previous makes ************)
	# remove coverage.out, nohup.out etc.
	find . -name '*.out' -type f -exec rm -fv {} +
	# remove compiled templates, which the tests leave in testdata.
	find . -name '*.htmc' -type f -exec rm -fv {} +
	rm -fv coverage.html
