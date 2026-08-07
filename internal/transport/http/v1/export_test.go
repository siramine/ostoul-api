package v1

// WSOriginAllowedForTest exposes wsOriginAllowed for unit tests.
func WSOriginAllowedForTest(deps Dependencies, origin string) bool {
	h := &Handler{deps: deps}
	return h.wsOriginAllowed(origin)
}
