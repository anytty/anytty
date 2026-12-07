// Package contracttest provides the transport-neutral contract suite for
// transport.Session implementations.
//
// It depends only on shared/transport and the Go standard library: no Pion,
// anytty-cloud, CLI, SDP/ICE, DataChannel or proto/access/wire imports are
// allowed here. Adapter packages call Run with a small Factory; the suite's
// own reference fake lives in this package's tests and never in production.
package contracttest
