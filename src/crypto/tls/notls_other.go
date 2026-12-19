//go:build !js

package tls

// The netdev does TLS on these targets.
var errNoTLS error
