// Package version exposes the SDK build version, embedded into the User-Agent
// header by the transport layer.
package version

// Version is the release main builds toward: bumped with the first change after
// a release, so that a commit install reports it too.
const Version = "0.29.0"
