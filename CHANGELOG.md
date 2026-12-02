# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/2.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-02

### Added

- Manage and import account-wide OneCloud SSH public keys with
  `oneprovider_ssh_key`. The resource does not assign or revoke keys on VMs.

### Changed

- Release artifacts use an RSA signing key for Terraform Registry
  compatibility. The supported release package is Linux amd64.

## [0.1.0] - 2026-12-01

### Added

- Unofficial OneProvider provider for Terraform 1.11 and later, using plugin
  protocol 6. Authenticate with environment variables or configure a separate
  credential pair for each provider alias.
- Discover accessible OneCloud projects and list VMs within an explicitly
  selected project.
- Browse OneCloud location, plan size, and OS template IDs. Confirm availability
  and pricing for the selected combination in OnePanel.
- Create, rename, import, and destroy OneCloud VMs in an explicit project.
  VMs can receive an SSH public key at creation. The provider retains state
  when deletion is uncertain and never approves a bandwidth-overage charge.
- The GitLab pilot package supports Linux amd64 via a Terraform filesystem
  mirror. The pilot was tested with Terraform 1.11.4 and 1.17.2.

[Unreleased]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/compare/v0.2.0...main
[0.2.0]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/compare/v0.1.0...v0.2.0
[0.1.0]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/releases/v0.1.0
