// SPDX-License-Identifier: Apache-2.0

package oneprovider

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/crypto/ssh"
)

var sshKeyIDPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,256}$`)

func ValidSSHKeyID(id string) bool {
	return sshKeyIDPattern.MatchString(id) && id != "." && id != ".."
}

func ValidSSHKeyName(name string) bool {
	return name != "" && strings.TrimSpace(name) == name &&
		strings.IndexFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

// SSHKeyFingerprint accepts one OpenSSH public key, excluding options and
// multiple lines, and disregards its comment when comparing key material.
func SSHKeyFingerprint(value string) string {
	value = strings.TrimSpace(value)
	if strings.ContainsAny(value, "\r\n\x00") {
		return ""
	}
	key, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(value))
	if err != nil || len(options) != 0 || len(rest) != 0 {
		return ""
	}
	if _, certificate := key.(*ssh.Certificate); certificate {
		return ""
	}
	return ssh.FingerprintSHA256(key)
}

type SSHKey struct {
	ID        string `json:"uuid"`
	Name      string `json:"name"`
	PublicKey string `json:"value"`
}

func (c *Client) ListSSHKeys(ctx context.Context) ([]SSHKey, error) {
	const operation = "list account SSH keys"
	var list struct {
		Keys []SSHKey `json:"keys"`
	}
	if err := c.do(ctx, operation, http.MethodGet, "/vm/sshkeys/list", nil, nil, &list); err != nil {
		return nil, err
	}
	if list.Keys == nil {
		return nil, invalidInventory(operation)
	}
	seen := make(map[string]struct{}, len(list.Keys))
	for _, key := range list.Keys {
		if !ValidSSHKeyID(key.ID) || !ValidSSHKeyName(key.Name) || !recordID(seen, key.ID) {
			return nil, invalidInventory(operation)
		}
	}
	return list.Keys, nil
}

func (c *Client) CreateSSHKey(ctx context.Context, name, publicKey string) error {
	const operation = "create account SSH key"
	if !ValidSSHKeyName(name) || SSHKeyFingerprint(publicKey) == "" {
		return &Error{Operation: operation, Kind: InputError}
	}
	return c.do(ctx, operation, http.MethodPost, "/vm/sshkey/new", nil,
		url.Values{"key_name": {name}, "key_value": {strings.TrimSpace(publicKey)}}, &struct{}{})
}

func (c *Client) RenameSSHKey(ctx context.Context, key SSHKey, name string) error {
	const operation = "rename account SSH key"
	if !ValidSSHKeyID(key.ID) || !ValidSSHKeyName(name) || SSHKeyFingerprint(key.PublicKey) == "" {
		return &Error{Operation: operation, Kind: InputError}
	}
	return c.do(ctx, operation, http.MethodPost, "/vm/sshkey/edit", nil,
		url.Values{"ssh_key": {key.ID}, "key_name": {name}, "key_value": {strings.TrimSpace(key.PublicKey)}}, &struct{}{})
}

func (c *Client) DeleteSSHKey(ctx context.Context, id string) error {
	const operation = "delete account SSH key"
	if !ValidSSHKeyID(id) {
		return &Error{Operation: operation, Kind: InputError}
	}
	return c.do(ctx, operation, http.MethodPost, "/vm/sshkey/delete", nil, url.Values{"ssh_key": {id}}, &struct{}{})
}
