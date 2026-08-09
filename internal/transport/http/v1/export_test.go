package v1

// WSOriginAllowedForTest exposes wsOriginAllowed for unit tests.
func WSOriginAllowedForTest(deps Dependencies, origin string) bool {
	h := &Handler{deps: deps}
	return h.wsOriginAllowed(origin)
}

// AllowsQueryAccessTokenForTest exposes query-token path allowlist for unit tests.
func AllowsQueryAccessTokenForTest(path string) bool {
	return allowsQueryAccessToken(path)
}

// BearerFromWSProtocolsForTest exposes Sec-WebSocket-Protocol bearer parsing.
func BearerFromWSProtocolsForTest(header string) string {
	return bearerFromWSProtocols(header)
}
