//go:build !unix

package shell

// fileIdentity is unavailable on platforms without Unix stat inodes.
func fileIdentity(string) (string, bool) { return "", false }
