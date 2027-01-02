# Developer tooling: lint, spellcheck, and the help target.

LINTDIRS=src/os/ src/reflect/
.PHONY: lint
lint: ## Lint source tree
	go tool github.com/mgechev/revive -version
	# TODO: lint more directories!
	# revive.toml isn't flexible enough to filter out just one kind of error from a checker, so do it with grep here.
	# Can't use grep with friendly formatter.  Plain output isn't too bad, though.
	# Use 'grep .' to get rid of stray blank line
	go tool github.com/mgechev/revive -config revive.toml compiler/... $$( find $(LINTDIRS) -type f -name '*.go' ) \
		| grep -v "should have comment or be unexported" \
		| grep '.' \
		| awk '{print}; END {exit NR>0}'

.PHONY: golangci-lint
golangci-lint: ## Run golangci-lint with the cgo flags of the LLVM build
	CGO_CPPFLAGS="$(CGO_CPPFLAGS)" CGO_CXXFLAGS="$(CGO_CXXFLAGS)" CGO_LDFLAGS="$(CGO_LDFLAGS)" $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.1-0.20261222221013-a37ed4eea9f3 run --build-tags byollvm,llvm22,osusergo

.PHONY: deadcode
deadcode: ## Report unreachable functions in the compiler
	# deadcode does not see calls from C, so skip the cgo callbacks and what they call.
	{ CGO_CPPFLAGS="$(CGO_CPPFLAGS)" CGO_CXXFLAGS="$(CGO_CXXFLAGS)" CGO_LDFLAGS="$(CGO_LDFLAGS)" $(GO) tool golang.org/x/tools/cmd/deadcode -test -tags "byollvm llvm22 osusergo" $(GOTESTPKGS) || echo "deadcode failed"; } \
		| grep -v -e 'unreachable func: tinygo_clang_' -e 'unreachable func: refMap.Get' \
		| awk '{print}; END {exit NR>0}'

# tinygo fix loads the host build of one package in TINYGOROOT/src per run.
# Packages without files for the host report a load error, which fix-check ignores.
# The host build does not contain the machine files of these targets.
GCROOTS_TARGETS = wasip1 bluepill arduino-zero feather-m4 pico teensy36 hifive1b maixbit
.PHONY: fix-check
fix-check: ## Check that tinygo fix reports no changes in src
	root=$$($(TINYGO) env TINYGOROOT) && cd "$$root/src" && find . -name '*.go' -not -path './net/*' -not -path '*/testdata/*' | sed 's|/[^/]*$$||' | sort -u \
		| while read -r d; do \
			x=; case $$d in ./internal/reflectlite) x="-slicesclip=false -slicescontains=false";; esac; \
			$(TINYGO) fix -diff -rangeint=false -slicesbackward=false -reflecttypeassert=false $$x $$d 2>/dev/null; \
		done \
		| awk '{print}; END {exit NR>0}'
	root=$$($(TINYGO) env TINYGOROOT) && cd "$$root/src" || exit 1; \
		status=0; for t in $(GCROOTS_TARGETS); do \
			$(TINYGO) fix -diff -tests=false -target=$$t -gcroots ./sync ./machine || status=1; \
			$(TINYGO) fix -diff -tests=false -target=$$t -gcroots -gcroots.types=hashmap ./runtime || status=1; \
		done; exit $$status

SPELLDIRSCMD=find . -mindepth 1 -maxdepth 1 -type d  | egrep -wv '.git|lib|llvm|src'; find src -mindepth 1 -maxdepth 1 | egrep -wv 'device|internal|net|vendor'; find src/internal -mindepth 1 -maxdepth 1 -type d | egrep -wv src/internal/wasi
.PHONY: spell
spell: ## Spellcheck source tree
	go tool github.com/golangci/misspell/cmd/misspell -error --dict misspell.csv -i 'ackward,devided,extint,rela' $$( $(SPELLDIRSCMD) ) *.go *.md

.PHONY: spellfix
spellfix: ## Same as spell, but fixes what it finds
	go tool github.com/golangci/misspell/cmd/misspell -w --dict misspell.csv -i 'ackward,devided,extint,rela' $$( $(SPELLDIRSCMD) ) *.go *.md

.PHONY: llvm-image-tag
llvm-image-tag: ## Print the tag of the prebuilt LLVM Docker image
	@sh tools/llvm-image-tag.sh

.PHONY: docker-llvm
docker-llvm: ## Build the LLVM base image (slow)
	docker build -t tinygo-llvm-build -f Dockerfile.llvm .

.PHONY: docker-tinygo
docker-tinygo: ## Build the TinyGo compiler image
	docker build -t tinygo-dev .

# https://www.client9.com/self-documenting-makefiles/
.PHONY: help
help:
	@awk -F ':|##' '/^[^\t].+?:.*?##/ {\
	gsub(/\$$\(LLVM_BUILDDIR\)/, "$(LLVM_BUILDDIR)"); \
        printf "\033[36m%-30s\033[0m %s\n", $$1, $$NF \
        }' $(MAKEFILE_LIST)
#.DEFAULT_GOAL=help
