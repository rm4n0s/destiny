// Package evidence is the private wire format between instrumented tests and destiny routes.
package evidence

const Directory = "DESTINY_ROUTES_DIR"

// Event identifies a live outcome. Only the source and route leave the test process.
type Event struct {
	File       string
	Line       int
	Route      string
	Checked    bool
	Test       bool
	CallerFile string
	CallerLine int
}
