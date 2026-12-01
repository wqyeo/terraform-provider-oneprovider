resource "oneprovider_ssh_key" "example" {
  name       = "example-key"
  public_key = trimspace(file(pathexpand("~/.ssh/id_ed25519.pub")))
}
