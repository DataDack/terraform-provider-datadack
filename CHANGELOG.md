# Changelog

## 0.2.1 - 2026-12-30

- A `datadack_launch_template` without `boot_disk_gb` can be created. It
  failed with "Provider produced inconsistent result after apply". The size is
  10 GB when it is left out.

## 0.2.0 - 2026-12-30

- Auto scaling: resources for launch templates, groups, scaling policies and
  schedules, and lookups for templates and groups. A group can replace its VMs
  when its template changes. Auto scaling is in early access; DataDack support
  opens it for an account.
- Load balancers: resources for load balancers, listeners, listener rules,
  target groups and their targets, and lookups for load balancers and target
  groups.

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
