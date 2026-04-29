// Module declaration — every Go project lives in a module.
// Path is the import root; we pick the GitHub URL by convention so anyone who
// `go install`s us gets a sensible binary name (`go-from-zero`).
module github.com/dev48v/go-from-zero

// Go toolchain version. 1.23 ships with `slog` in stdlib and the routing
// patterns (`http.ServeMux` with method-aware patterns) we use later.
go 1.23
