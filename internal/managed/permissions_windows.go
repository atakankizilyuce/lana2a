package managed

import "os"

// The Windows bootstrap checks file types and relies on profile ACLs.
func safePermissions(os.FileInfo) bool { return true }
