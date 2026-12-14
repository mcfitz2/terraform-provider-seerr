package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/mcfitz2/terraform-provider-seerr/internal/provider"
)

// version is set by goreleaser.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run the provider with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/mcfitz2/seerr",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}

//go:generate go tool tfplugindocs generate --provider-name seerr
