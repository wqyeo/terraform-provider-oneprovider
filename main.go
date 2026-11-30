// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"gitlab.com/wqyeo/oneprovider-terraform-provider/internal/provider"
)

const address = "registry.terraform.io/wqyeo/oneprovider"

// Release builds set version through -ldflags.
var version = "dev"

func main() {
	debug := flag.Bool("debug", false, "start the provider in debugger reattach mode")
	showVersion := flag.Bool("version", false, "print the provider version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address:         address,
		ProtocolVersion: 6,
		Debug:           *debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
