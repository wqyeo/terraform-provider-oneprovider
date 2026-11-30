// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/provider"
)

const address = "registry.terraform.io/wqyeo/oneprovider"

// Release builds set version through -ldflags.
var version = "dev"

func main() {
	debug := flag.Bool("debug", false, "start the provider in debugger reattach mode")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address:         address,
		ProtocolVersion: 6,
		Debug:           *debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
