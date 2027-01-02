module github.com/LongTermSupport/lts-agentic-ccy/qa

go 1.26.10

tool (
	github.com/LongTermSupport/go-qa-ci/cmd/go-qa
	golang.org/x/vuln/cmd/govulncheck
)

// The image version gate reads the Dockerfile as the launcher does, from this checkout.
replace github.com/LongTermSupport/lts-agentic-ccy => ../

require (
	github.com/LongTermSupport/go-qa-ci v0.30.1
	github.com/LongTermSupport/lts-agentic-ccy v0.0.0-00010101000000-000000000000
	github.com/LongTermSupport/lts-agentic-go-kit v0.26.0
	github.com/LongTermSupport/lts-agentic-go-kit/qa v0.18.0
	github.com/pelletier/go-toml/v2 v2.4.3
	go.yaml.in/yaml/v3 v3.0.5
	golang.org/x/tools v0.53.0
	mvdan.cc/sh/v3 v3.15.0
)

require (
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/telemetry v0.0.0-20261116191925-e77a43154acb // indirect
	golang.org/x/vuln v1.9.0 // indirect
)
