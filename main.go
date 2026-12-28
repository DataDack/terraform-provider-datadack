// Command terraform-provider-datadack lets Terraform manage DataDack Cloud.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/DataDack/terraform-provider-datadack/internal/provider"
)

var version = "dev" // set by the release build

func main() {
	debug := flag.Bool("debug", false, "run so that a debugger can attach")
	flag.Parse()
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/DataDack/datadack",
		Debug:   *debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
