//go:build arm64

package fs

import _ "embed"

//go:embed assets/rootfs_arm64.tar.gz
var rootfsTar []byte
