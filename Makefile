# Local entry points for the author SDK. CI runs `lint`, `test` and `cover`,
# one step per target; nothing here pushes or publishes.
SHELL := /bin/sh
GO ?= go

# The production packages the coverage gate measures are discovered from the
# build, so a package added later enters the denominator the moment it
# compiles — with no test of its own it counts as zero instead of being
# silently skipped. Only the test-support package is excluded; it is imported
# from _test.go files alone.
empty :=
space := $(empty) $(empty)
comma := ,
COVERAGE_EXCLUDE ?= github.com/tsic404/kos-sdk/internal/sdktest
COVERAGE_PKGS := $(filter-out $(COVERAGE_EXCLUDE),$(shell $(GO) list -f '{{if or .GoFiles .CgoFiles}}{{.ImportPath}}{{end}}' ./...))
COVERAGE_PKG_PATHS := $(subst $(space),$(comma),$(strip $(COVERAGE_PKGS)))
COVERAGE_MIN ?= 80
COVERAGE_PROFILE ?= coverage.out


.PHONY: all lint fmt-check vet test cover check-cover clean

all: lint test

# fmt-check fails on any file gofmt would rewrite, so a stale format cannot hide
# behind a passing test run.
fmt-check:
	@unformatted=$$(gofmt -l $$(git ls-files '*.go')); \
	if [ -n "$$unformatted" ]; then \
		echo "gofmt required for:"; echo "$$unformatted"; exit 1; \
	fi

vet:
	$(GO) vet ./...

lint: fmt-check vet

# test runs the unit suite; the client needs no cluster.
test:
	$(GO) test ./...

# cover runs the unit suite under coverage and fails when production statement
# coverage falls below COVERAGE_MIN. The gate compares raw statement counts from
# the profile, merged per block, so a value that would round up in a printed
# percent (79.96% shown as "80.0%") cannot pass. `check-cover` judges an
# existing profile on its own.
cover:
	@if [ -z "$(strip $(COVERAGE_PKGS))" ]; then echo "no production package discovered"; exit 1; fi
	$(GO) test $(COVERAGE_PKGS) -coverpkg=$(COVERAGE_PKG_PATHS) -coverprofile=$(COVERAGE_PROFILE) -count=1
	@$(MAKE) --no-print-directory check-cover

check-cover:
	@awk -v min="$(COVERAGE_MIN)" 'NR > 1 { key = $$1; n = $$2; c = $$3 + 0; if (!(key in seen)) { seen[key] = 1; total += n } if (c > 0) covered[key] = n } END { if (total == 0) { print "coverage profile carries no statement"; exit 1 } for (key in covered) hit += covered[key]; if (hit * 100 < min * total) { printf "coverage %d/%d statements (%.2f%%) is below the required %s%%\n", hit, total, 100 * hit / total, min; exit 1 } printf "coverage %d/%d statements (%.2f%%) meets the required %s%%\n", hit, total, 100 * hit / total, min }' $(COVERAGE_PROFILE)

clean:
	$(GO) clean -testcache
