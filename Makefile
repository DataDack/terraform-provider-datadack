.PHONY: check docs

TERRAFORM ?= terraform

check:
	@test -z "$$(gofmt -l internal main.go)" || { gofmt -l internal main.go; exit 1; }
	$(TERRAFORM) fmt -check -recursive examples
	go vet ./...
	go test ./...

# Writes docs/ from the schemas and examples. Needs terraform on the PATH.
docs:
	scripts/latest-version.sh
	cd tools && go build -o ../dist/tfplugindocs github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs
	dist/tfplugindocs generate --provider-name datadack --rendered-provider-name DataDack
