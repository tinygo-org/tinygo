package tls

import "errors"

// A browser has no netdev to offload TLS to, and this package does no TLS itself.
var errNoTLS = errors.New("tls: no TLS on js without the tinygo.gotls build tag")
