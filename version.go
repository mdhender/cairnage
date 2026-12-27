// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: MIT

package cairnage

import (
	"github.com/maloquacious/semver"
)

var (
	version = semver.Version{
		Major:      0,
		Minor:      25,
		Patch:      1,
		PreRelease: "alpha",
	}
)

func Version() semver.Version {
	return version
}
