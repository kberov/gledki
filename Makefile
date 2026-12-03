# The commands with a pipe must fail, when any command in the pipe fails.
SHELL := /bin/bash
.SHELLFLAGS := -o pipefail -c

# Packages and flags passed to `go test` by the `test` target. For example:
# make test TESTFLAGS='-run TestExecAllocs -count=1 -v'
PKGS ?= ./...
TESTFLAGS ?=

# Which benchmarks the `bench` target runs, how many times (also for
# `bench_compare`), and the file it writes (over the old one).
BENCH ?= Compare
BENCH_COUNT ?= 6
BENCH_FILE ?= compare.txt

# The revision, with which the `bench_compare` target compares the files in
# the working tree (by default the last release), and the benchmarks it runs.
# For example:
# make bench_compare BASE=HEAD
BASE ?= $(shell git describe --tags --abbrev=0)
BENCH_COMPARE ?= Compare/page=/engine=Gledki

.PHONY: default all fmt lint readme readme_check test bench bench_compare clean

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

# README.md is made from the template internal/readme/README.md, the
# documentation of the package and its examples. Do not change it by hand.
readme:
	$(info ******************** writing README.md ********************)
	go run ./internal/readme

readme_check:
	$(info ******************** checking README.md ********************)
	go run ./internal/readme -check

# The tests run twice: the race detector makes the code slower and may change
# what is allocated, so the tests, which count allocations, must also pass
# without it.
test: readme_check clean lint
	$(info ******************** running tests ********************)
	go test -failfast $(TESTFLAGS) -coverprofile=coverage.out $(PKGS)
	go test -failfast -race $(TESTFLAGS) $(PKGS)
	# go tool cover -html=coverage.out

bench:
	$(info ******************** running benchmarks ********************)
	go test -run XXX -bench '$(BENCH)' -count $(BENCH_COUNT) . | tee '$(BENCH_FILE)'

# Takes the old code from the history, so there is nothing to measure and keep
# before a change. Both versions are measured now, on the same machine and with
# the same Go (GOTOOLCHAIN: otherwise BASE could be compiled with the older Go
# from its go.mod), and take turns, so a machine, which slows down meanwhile,
# slows down both. A benchmark, which BASE does not have, is shown without a
# comparison. Everything is done in a temporary directory.
bench_compare:
	$(info ******************** comparing with $(BASE) ********************)
	@command -v benchstat >/dev/null || { \
		echo 'benchstat is missing: go install golang.org/x/perf/cmd/benchstat@latest'; exit 1; }
	@set -e; dir=$$(mktemp -d); trap 'rm -rf "$$dir"' EXIT; \
	mkdir "$$dir/base"; git archive '$(BASE)' | tar -x -C "$$dir/base"; \
	export GOWORK=off GOTOOLCHAIN=$$(go env GOVERSION); \
	(cd "$$dir/base" && go test -c -o "$$dir/base.test" .); \
	go test -c -o "$$dir/new.test" .; \
	flags="-test.run=XXX -test.bench=$(BENCH_COMPARE)"; \
	for i in $$(seq $(BENCH_COUNT)); do \
		echo "run $$i of $(BENCH_COUNT)"; \
		(cd "$$dir/base" && ../base.test $$flags >> ../base.txt); \
		"$$dir/new.test" $$flags >> "$$dir/new.txt"; \
	done; \
	benchstat '$(BASE)'="$$dir/base.txt" new="$$dir/new.txt"

# Does not remove the files written by bench: they are kept for comparing.
clean:
	$(info ************* cleaning artefacts from previous makes ************)
	# remove coverage.out, nohup.out etc.
	find . -name '*.out' -type f -exec rm -fv {} +
	# remove compiled templates, which the tests leave in testdata.
	find . -name '*.htmc' -type f -exec rm -fv {} +
	rm -fv coverage.html
