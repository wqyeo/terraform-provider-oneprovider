terraform {
  required_version = ">= 1.11"

  required_providers {
    oneprovider = {
      source  = "wqyeo/oneprovider"
      version = "~> 0.1.0"
    }
  }
}

variable "project_uuid" {
  description = "UUID of the existing OneCloud project."
  type        = string
}

variable "hostname" {
  description = "Hostname of the disposable or managed VM."
  type        = string
}

variable "location_id" {
  description = "Location ID reported by oneprovider_vm_locations."
  type        = string
}

variable "size_id" {
  description = "Enabled plan size ID available at the selected location."
  type        = string
}

variable "template_id" {
  description = "OS template ID compatible with the selected location and plan."
  type        = string
}

variable "ssh_public_key" {
  description = "Existing SSH public key to pass at creation. Omit this when importing."
  type        = string
  default     = null
}

resource "oneprovider_vm" "example" {
  project_uuid   = var.project_uuid
  hostname       = var.hostname
  location_id    = var.location_id
  size_id        = var.size_id
  template_id    = var.template_id
  ssh_public_key = var.ssh_public_key
}
