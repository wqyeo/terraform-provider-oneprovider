terraform {
  required_version = ">= 1.11"

  required_providers {
    oneprovider = {
      source = "wqyeo/oneprovider"
    }
  }
}

provider "oneprovider" {}
