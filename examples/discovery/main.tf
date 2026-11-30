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
  description = "UUID of the OneCloud project to inventory."
  type        = string
}

data "oneprovider_vm_projects" "available" {}
data "oneprovider_vm_locations" "available" {}
data "oneprovider_vm_sizes" "available" {}
data "oneprovider_vm_templates" "available" {}

data "oneprovider_vms" "scoped" {
  project_uuid = var.project_uuid
}

output "project_names" {
  value = { for id, project in data.oneprovider_vm_projects.available.projects : id => project.name }
}

output "vm_hostnames" {
  value = { for id, vm in data.oneprovider_vms.scoped.vms : id => vm.hostname }
}

output "locations" {
  value = data.oneprovider_vm_locations.available.locations
}

output "sizes" {
  value = data.oneprovider_vm_sizes.available.sizes
}

output "templates" {
  value = data.oneprovider_vm_templates.available.templates
}
