# OneProvider Terraform Provider

An unofficial Terraform provider for OneProvider. The initial release targets
OneCloud discovery and the VM lifecycle. See the [implementation plan](docs/plan.md)
for scope and the [changelog](CHANGELOG.md) for notable changes.

## Local development

Install the Go and Terraform releases pinned in [`.tool-versions`](.tool-versions)
(for example, with `mise install`). The provider uses Terraform plugin protocol 6
and targets Terraform CLI 1.11 or later.

From the repository root:

```sh
go test ./...
go build -o bin/terraform-provider-oneprovider .
```

To load the local build, create a dedicated Terraform CLI configuration file
outside the repository. Set the override to the absolute path of `bin`:

```hcl
provider_installation {
  dev_overrides {
    "wqyeo/oneprovider" = "/absolute/path/to/repository/bin"
  }
  direct {}
}
```

Then check the provider schema without contacting the Terraform Registry:

```sh
TF_CLI_CONFIG_FILE=/absolute/path/to/dev.tfrc \
  terraform -chdir=examples/provider providers schema -json
```

Skip `terraform init` for this development override; `init` still tries to
resolve a published version.

## Discovering OneCloud options

Set `ONEPROVIDER_API_KEY` and `ONEPROVIDER_CLIENT_KEY` in your environment. Use
`oneprovider_vm_projects` to find the project UUID and `oneprovider_vms` to list
VMs in that project. Discovery omits OneCloud's default entry when it has no
usable UUID. The `oneprovider_vm_locations`, `oneprovider_vm_sizes`, and
`oneprovider_vm_templates` data sources list candidate IDs. Join a location's
`available_size_ids` to the `sizes` map to narrow your options. Confirm the project,
location, plan, OS template, and price together in OnePanel before provisioning;
the catalogs do not establish that an arbitrary combination is available.

See the [discovery example](examples/discovery/) and the generated
[provider reference](docs/index.md). With Go, Terraform and `jq` installed,
regenerate the references with `bash .gitlab/ci/generate-docs.sh --write`.

The [VM example](examples/vm/) covers provisioning, import, and cleanup.

## License

The provider codebase, including CI configuration, is licensed under
[Apache License 2.0](LICENSE). The implementation plan and companion planning
documents are licensed under [CC BY 4.0](docs/LICENSE.md).
