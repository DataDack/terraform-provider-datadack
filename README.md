# Terraform Provider for DataDack

Manage [DataDack Cloud](https://datadack.cloud) with Terraform or OpenTofu.

```terraform
resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}
```

**Not released yet.** So far it covers VPCs, subnets, security groups and their
rules. The pages in [docs](docs/index.md) describe every setting.

It works with Terraform 1.5 or newer and with OpenTofu.

## Good to know

- The access key is read from `DATADACK_ACCESS_KEY`. It is never saved in the
  state.
- A security group made by Terraform starts without rules. In the console it
  would start with one that allows all outbound traffic.
- `terraform destroy` does not delete a VPC that holds things Terraform did not
  make. It lists them instead.

[CONTRIBUTING.md](CONTRIBUTING.md) explains how to add a resource. Licensed
under [Apache 2.0](LICENSE).
