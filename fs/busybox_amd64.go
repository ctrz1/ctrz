//go:build amd64

package fs

import _ "embed"

//go:embed assets/rootfs_amd64.tar.gz
var rootfsTar []byte