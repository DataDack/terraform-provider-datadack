---
page_title: "Getting started"
description: |-
  Sign in, make a network, and delete it again.
---

# Getting started

You need [Terraform](https://developer.hashicorp.com/terraform/install) 1.5 or
newer, or OpenTofu, and a DataDack account. This guide makes a VPC and a subnet.
Both are free.

## 1. Sign in

On your own computer, use the [DataDack CLI](https://github.com/DataDack/cli)
0.3.4 or newer:

```shell
ddc login --profile terraform
export DATADACK_PROFILE=terraform
```

A browser sign-in ends after 24 hours. In CI use an access key instead, from
your CI's secret store:

```shell
export DATADACK_ACCESS_KEY=...
```

Never write a key in a `.tf` file. The provider does not save it in the state.

## 2. Describe the network

Save this as `main.tf`:

```terraform
terraform {
  required_providers {
    datadack = {
      source  = "DataDack/datadack"
      version = "~> 0.1"
    }
  }
}

provider "datadack" {}

resource "datadack_vpc" "main" {
  name   = "shop"
  cidr   = "10.0.0.0/16"
  region = "ap-south-3"
}

resource "datadack_subnet" "app" {
  name              = "app-1"
  vpc_id            = datadack_vpc.main.id
  cidr              = "10.0.0.0/24"
  availability_zone = "ap-south-3a"
}
```

## 3. Make it, change it, delete it

```shell
terraform init     # downloads the provider
terraform plan     # shows what would change
terraform apply    # does it, after you say yes
terraform destroy  # deletes what these files made
```

Always read the plan. `destroy` or `must be replaced` means that something is
deleted.

## Before you add a VM

VMs, disks and static IPs cost money, and are billed monthly unless you set
`billing_cycle = "hourly"`. A monthly one is charged when it is made, also when
you delete it the same day, and a monthly VM cannot be destroyed before its
billing month ends. An hourly one can go at any time. Hourly VMs need hourly
billing on your account: without it, `apply` fails. See [datadack_vm](../resources/vm.md).

## Things you already have

Terraform only touches what is in its state. To manage something you made in the
console, write its resource block and import it, for example:

```shell
terraform import datadack_vpc.main VPC_ID
```

Then run `terraform plan`, and change the file until the plan is empty.

Next: [keep the state in a safe place](state.md).
