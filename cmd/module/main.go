package main

import (
	"receptionbotweb"
	"receptionbotweb/luma"

	gComponent "go.viam.com/rdk/components/generic"
	"go.viam.com/rdk/module"
	"go.viam.com/rdk/resource"
	gService "go.viam.com/rdk/services/generic"
)

func main() {
	module.ModularMain(resource.APIModel{API: gComponent.API, Model: receptionbotweb.Model})
	module.ModularMain(resource.APIModel{API: gService.API, Model: luma.Model})
}
