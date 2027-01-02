module github.com/havluma/maren

go 1.27.0

toolchain go1.27.4

require (
	github.com/BurntSushi/toml v1.6.0
	github.com/havluma/carrier v0.0.0-20261230171220-84fda8946ad3
	github.com/havluma/oar v0.2.2
	github.com/havluma/vessel v0.0.0-20270102123842-f0eb36d7d407
	github.com/spf13/cobra v1.10.2
	github.com/spf13/pflag v1.1.0
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
)

require github.com/inconshreveable/mousetrap v1.1.0 // indirect

tool github.com/havluma/vessel/cmd/vessel
