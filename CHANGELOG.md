# Changelog

## 0.1.1 - 2026-12-29

- The rule that a VM stays until its billing month ends is for monthly VMs, not
  hourly ones. The plan now warns about it for monthly VMs, and an hourly VM can
  be destroyed at any time.
- `terraform destroy` says until when a monthly VM stays and what you can do.

## 0.1.0 - 2026-12-29

The first release.

- Resources and lookups for VPCs, subnets and security groups, and a resource for
  security group rules.
- A lookup for availability zones.
- Resources and lookups for SSH keys, static IPs, disks and Linux VMs, and
  resources that attach static IPs and disks to VMs.
- Lookups for images and machine types.
- Sign-in with a profile of the DataDack CLI.
- Hourly billing for VMs, disks and static IPs.
