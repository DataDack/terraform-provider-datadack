.PHONY: check docs library

# datadack-go is private for now, so the tests on GitHub cannot fetch it. They
# use the copy in .library, which "make library" adds to. Remove the folder, the
# target and the settings in test.yml once datadack-go is public.
LIBRARY = github.com/!data!dack/datadack-go/@v
TERRAFORM ?= terraform

check:
	@test -z "$$(gofmt -l internal main.go)" || { gofmt -l internal main.go; exit 1; }
	$(TERRAFORM) fmt -check -recursive examples
	go vet ./...
	go test ./...

# Writes docs/ from the schemas and examples. Needs terraform on the PATH.
docs:
	cd tools && go build -o ../dist/tfplugindocs github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs
	dist/tfplugindocs generate --provider-name datadack --rendered-provider-name DataDack

library:
	mkdir -p '.library/$(LIBRARY)'
	v=$$(go list -m -f '{{.Version}}' github.com/DataDack/datadack-go) && \
	for f in info mod zip; do cp "$$(go env GOMODCACHE)/cache/download/$(LIBRARY)/$$v.$$f" '.library/$(LIBRARY)/'; done
