# OneProvider Terraform Provider

An unofficial Terraform provider for OneProvider. The initial release targets
OneCloud discovery and the VM lifecycle. See the [implementation plan](docs/plan.md)
for scope and release status.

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

## License

The provider codebase, including CI configuration, is licensed under
[Apache License 2.0](LICENSE). The implementation plan and companion planning
documents are licensed under [CC BY 4.0](docs/LICENSE.md).
