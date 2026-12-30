# Terraform Provider for DataDack

Manage [DataDack Cloud](https://datadack.cloud) with Terraform.

```terraform
terraform {
  required_providers {
    datadack = {
      source  = "DataDack/datadack"
      version = "~> 0.8"
    }
  }
}

resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}
```

New here? Follow [Getting started](docs/guides/getting-started.md). For a team, also read
[Keeping the state in S3](docs/guides/state.md).

It covers networks with their routes, NAT gateways, VPNs and peerings, security
groups, SSH keys, static IPs, disks, Linux VMs, load balancers and auto scaling. The pages in [docs](docs/index.md) describe every setting.

It works with Terraform 1.5 or newer. The tests also run with OpenTofu, but the
provider is not in the OpenTofu registry yet.

## Good to know

- Sign in with `DATADACK_ACCESS_KEY`, or with a profile of the DataDack CLI:
  `profile = "NAME"`. Neither is ever saved in the state.
- A security group made by Terraform starts without rules. In the console it
  would start with one that allows all outbound traffic.
- `terraform destroy` does not delete a VPC that holds things Terraform did not
  make, or a VM that has snapshots. It lists them instead.
- VMs, disks and static IPs are billed monthly unless `billing_cycle = "hourly"`,
  and the rest of the first month is charged at once.
- A monthly VM stays until its billing month ends, so `terraform destroy` is
  refused before that. DataDack support can delete it earlier. An hourly VM can be
  destroyed at any time.
- Terraform stops a running VM for a change only with `allow_stopping_vm = true`.
  Attaching or detaching a static IP always restarts the VM, and the plan warns
  about it.

[CONTRIBUTING.md](CONTRIBUTING.md) explains how to add a resource. Licensed
under [Apache 2.0](LICENSE).
