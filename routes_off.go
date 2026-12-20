//go:build !destiny_routes

package destiny

// In normal builds the compiler removes both calls.
func routeGrew(*Leaf)              {}
func routeAsked(*Leaf, string)     {}
func routesSelected(*Tree, string) {}
