// Command driver is the go vet tool that runs ccy's project rules:
//
//	go vet -vettool=<built driver> ./...
//
// go-qa (go-qa-ci, configured by qa/go-qa.toml) builds it for each run and uses it as go vet's
// tool over the root module; go-qa-ci's driver registers its bundled analyzers beside the rules
// here.
package main

import (
	"github.com/LongTermSupport/go-qa-ci/driver"
	"golang.org/x/tools/go/analysis"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/rules"
)

func analyzers() []*analysis.Analyzer {
	return rules.All()
}

func main() {
	driver.Main(analyzers()...)
}
