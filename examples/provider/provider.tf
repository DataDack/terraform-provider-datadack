terraform {
  required_providers {
    datadack = {
      source  = "DataDack/datadack"
      version = "~> 0.3"
    }
  }
}

# Reads the access key from the environment variable DATADACK_ACCESS_KEY.
provider "datadack" {}
