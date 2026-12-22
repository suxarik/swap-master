.PHONY: build test vet cross size screens brand clean

# small by default: no symbol table, no DWARF, no build paths (about 30% smaller)
build:
	go build -trimpath -ldflags "-s -w" -o swap-master .

test:
	go test ./...

vet:
	gofmt -l . && go vet ./...

# compile every target, as CI does
cross:
	@for t in linux/amd64 linux/arm64 darwin/arm64 darwin/amd64 windows/amd64 freebsd/amd64; do \
	  echo "== $$t"; GOOS=$${t%/*} GOARCH=$${t#*/} go vet ./... && GOOS=$${t%/*} GOARCH=$${t#*/} go build -o /dev/null . || exit 1; \
	done

# binary size and runtime footprint (memory, CPU), see docs/FOOTPRINT.md
size:
	./tools/size.sh

# regenerate documentation screenshots (synthetic data) and brand assets
screens:
	./tools/screenshots.sh
brand:
	./tools/brand.sh

clean:
	rm -f swap-master
