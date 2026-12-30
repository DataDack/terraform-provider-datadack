# Working on the provider

You need Go and Terraform. `make check` runs every test against a DataDack API
in memory: no account, no cost.

## Where things are

| Folder | What it holds |
| --- | --- |
| `internal/provider` | The settings, the list of resources, and tests that cover all of them |
| `internal/service/<service>` | One folder per service, with a resource, a lookup and a test file for each resource |
| `internal/framework` | Shared fields, checks, errors and time limits |
| `internal/providertest` | Runs a configuration with a real Terraform |
| `examples` | Shown in the docs, and run by the tests |
| `templates/guides` | The guides, copied into `docs` |
| `docs` | Written by `make docs`. Do not edit it by hand |

All calls to DataDack go through
[datadack-go](https://github.com/DataDack/datadack-go). Never call the API from
here.

## Adding a resource

1. Add its calls to `datadack-go`, and its routes to `datadacktest` there.
   Then bring them in: `go get github.com/DataDack/datadack-go@latest`
2. Make the files:
   `go run ./internal/scaffold -service compute -name ssh_key -type SSHKey`
3. Fill in every TODO and list the resource in `internal/provider/provider.go`.
4. Run `make docs check`.

## Rules

- Every field is updatable, replaces the resource, or is read-only. A test
  fails when one is not.
- Save the state as soon as something exists, before waiting for it. Otherwise
  a failure leaves it behind, unknown to Terraform.
- Only `datadack.IsNotFound` means that something is gone.
- Never delete what Terraform did not make. Check first, and list it.
- After a release, a field's name and meaning stay. Changing how a field is
  saved needs a state upgrade step.

## Testing with another program

    TF_ACC_TERRAFORM_PATH=/path/to/terraform make check

For OpenTofu, also set `TF_ACC_PROVIDER_HOST=registry.opentofu.org` and
`TF_ACC_PROVIDER_NAMESPACE=hashicorp`.

## Releasing

Turn `## Unreleased` in the changelog into `## 1.2.0 - 2026-12-25` and merge that,
after `make docs`, which puts the new version into the examples.
Then tag that commit on main: `git tag v1.2.0 && git push origin v1.2.0`. The build is signed
and becomes a GitHub release, and the Terraform Registry picks it up from there.
A published version cannot be changed, only followed by a newer one.
