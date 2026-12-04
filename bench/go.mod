module github.com/hosmelq/anydoc-go/bench

go 1.27

replace github.com/hosmelq/anydoc-go => ../

require (
	github.com/hosmelq/anydoc-go v0.0.0-00010101000000-000000000000
	github.com/tetratelabs/wazero v1.12.0
)

require golang.org/x/sys v0.44.0 // indirect
