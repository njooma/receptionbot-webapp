package main

import (
	"go.viam.com/rdk/components/generic"
	"go.viam.com/rdk/module"
	"go.viam.com/rdk/resource"
	"receptionbotweb"
)

func main() {
	module.ModularMain(resource.APIModel{API: generic.API, Model: receptionbotweb.Model})
}
