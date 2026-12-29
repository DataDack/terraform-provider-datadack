---
page_title: "Keeping the state in S3"
description: |-
  Share the Terraform state with your team, and protect it.
---

# Keeping the state in S3

Terraform writes down what it made in a file, the state. By default that is
`terraform.tfstate` in your folder. If you lose it, Terraform no longer knows
your resources, although they keep running and keep costing money. If two people
each have their own, they undo each other's work.

For anything that matters, keep the state in a bucket. DataDack does not store
Terraform states, so this guide uses Amazon S3.

## 1. Make a bucket

Do this once. Turn on versioning, so that you can go back to an older state:

```shell
aws s3api create-bucket --bucket my-company-terraform --region ap-south-1 \
  --create-bucket-configuration LocationConstraint=ap-south-1
aws s3api put-bucket-versioning --bucket my-company-terraform \
  --versioning-configuration Status=Enabled
```

New buckets are private and encrypted. Keep it so: a state can hold secrets, such
as those in a VM's `user_data`.

## 2. Tell Terraform to use it

```terraform
terraform {
  backend "s3" {
    bucket       = "my-company-terraform"
    key          = "shop/terraform.tfstate"
    region       = "ap-south-1"
    encrypt      = true
    use_lockfile = true
  }
}
```

`use_lockfile` stops two people from changing things at the same time. It needs
Terraform 1.11 or OpenTofu 1.10. With an older version, leave it out and
set `dynamodb_table` to a DynamoDB table with the string key `LockID`.

Use a different `key` for every project and for every environment.

## 3. Move the state you have

```shell
terraform init -migrate-state
terraform plan
```

The plan must show no changes. Only then delete the old `terraform.tfstate` and
its backup.

## Two sign-ins

The bucket uses your AWS sign-in, for example `AWS_PROFILE`. The provider uses
your DataDack one. Neither sees the other.

## Never in git

Add this to `.gitignore`. Do commit `.terraform.lock.hcl`: it pins the
provider's version.

```
.terraform/
*.tfstate
*.tfstate.*
```
