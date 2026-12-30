# Changelog

## 0.8.0 - 2026-12-30

- `datadack_app`: web apps that DataDack builds from a GitHub repository.
- `datadack_app_hostname` and `datadack_app_hostname_verification`: names of your
  own domain for an app.
- `datadack_certificate`: TLS certificates that you got elsewhere, for hostnames
  and load balancers.

## 0.7.0 - 2026-12-30

- `datadack_api`, `datadack_api_integration` and `datadack_api_route`: HTTP APIs
  whose routes call functions and other web servers.
- `datadack_api_authorizer`: lets in only callers with a token (JWT), or those
  that a function accepts.
- `datadack_api_stage` and `datadack_api_deployment`: versions of an API with
  their own variables and limits.
- `datadack_api_key` and `datadack_api_usage_plan`: keys for callers, with a
  limit and a quota.

## 0.6.0 - 2026-12-30

- `datadack_function`: serverless functions, made of files in the configuration.
- `datadack_function_url` and `datadack_function_schedule`: call a function from
  the web, or again and again.

## 0.5.0 - 2026-12-30

- `datadack_iam_policy`, `datadack_iam_role` and `datadack_iam_group`, with
  `datadack_iam_policy_attachment`, `datadack_iam_role_assignment` and
  `datadack_iam_group_membership`: who may do what in the account. Lookups for
  policies, also the ready ones of DataDack, and for users.
- `datadack_access_key`: access keys of users, limited to some actions or to a
  time.
- `datadack_alarm` and `datadack_alert_channel`: alarms on metrics, sent to
  Discord, a webhook or Jira.

## 0.4.0 - 2026-12-30

- `datadack_vm_snapshot`, `datadack_snapshot_schedule` and
  `datadack_snapshot_schedule_attachment`: snapshots of VMs, also at fixed times.
- `datadack_domain` and `datadack_domain_verification`: prove that a domain is
  yours, together with the provider of its DNS.

## 0.3.1 - 2026-12-30

- The examples in the documentation ask for the current version, and every
  release now updates them.
- The documentation no longer says that the provider can be installed with
  OpenTofu. It is not in the OpenTofu registry yet.

## 0.3.0 - 2026-12-30

Networking.

- `datadack_nat_gateway`, `datadack_route_table` and `datadack_route`: internet
  access for private subnets, and routes to peerings and VMs. Lookups for NAT
  gateways and route tables, including the main one of a VPC.
- `datadack_vpn_gateway` with `datadack_vpn_user` for devices (WireGuard and
  OpenVPN), and with `datadack_customer_gateway` and `datadack_vpn_connection`
  for whole networks. A VPN gateway never creates a NAT gateway by itself.
- `datadack_vpc_peering` and `datadack_vpc_peering_accepter`, also between
  accounts.
- `datadack_network_acl` with its rules and associations, turned on for a VPC
  with `enable_network_acls`.
- `datadack_ip_set` and lookups for IP sets and those that DataDack keeps up to
  date, for security group rules.
- `datadack_network_interface` and `datadack_network_interface_attachment`.
## 0.2.2 - 2026-12-30

- `datadack_autoscaling_group`: a change that is to replace the VMs is refused at
  plan time when they cannot be replaced, because `min_healthy_percent` is 100
  and there is no room for one more VM. Until now the apply succeeded and the
  VMs kept the old template.
- `datadack_autoscaling_group`: plans warn when DataDack stopped replacing VMs
  before all of them had the new version of the launch template.
- Auto scaling is open to every account.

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
