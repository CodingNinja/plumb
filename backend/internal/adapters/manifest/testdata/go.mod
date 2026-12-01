module example.com/plumb // main module

go 1.22

toolchain go1.22.3

require github.com/a/b v1.2.3

require (
	github.com/c/d v0.4.0
	github.com/e/f v2.0.0+incompatible // indirect
)
