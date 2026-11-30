# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/2.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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

[Unreleased]: https://gitlab.com/wqyeo/oneprovider-terraform-provider/-/commits/main
