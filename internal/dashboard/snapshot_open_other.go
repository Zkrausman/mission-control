//go:build !unix

package dashboard

// ReadSnapshot still checks the original file type and opened file identity.
const snapshotOpenFlags = 0
