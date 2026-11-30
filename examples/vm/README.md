# Manage a OneCloud VM

Use the [discovery example](../discovery/) to find an explicit project UUID
and compatible location, size, and template IDs. Confirm the tuple and current
price in OnePanel. Configure `ONEPROVIDER_API_KEY` and
`ONEPROVIDER_CLIENT_KEY` in the environment. Set `ssh_public_key` to your
existing public key for a new VM. Never supply a private key to Terraform.

Run `terraform plan` before `terraform apply`. Changing the size, location,
template, or public key replaces the VM. Changing its project is rejected.
The provider waits up to 10 minutes for create and three minutes each for
rename and destroy, or less if the Terraform operation is cancelled.

To adopt an existing VM, enter its current configuration, leave
`ssh_public_key` unset, and import its scoped identity:

```sh
terraform import oneprovider_vm.example "$PROJECT_UUID/$VM_ID"
terraform plan
```

Review `terraform plan -destroy` before cleanup with `terraform destroy`.
The provider retains state if it cannot verify cleanup or if OneCloud quotes
a bandwidth overage. It never approves that charge.

If a write fails without a confirmed result, check the project and hostname
in OnePanel before retrying. If you find a VM created by the failed apply,
inspect Terraform state first. Import it only if Terraform has not already
retained the correct VM identity. See the
[lifecycle recovery notes](../../docs/terraform-design.md#vm-lifecycle-and-failure-recovery).
