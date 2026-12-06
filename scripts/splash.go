package scripts

import _ "embed"

// Splash is what the opening animation asks each machine (after Exp): how many sessions it has inside $2, the
// profile's only= folder (all of them when empty), and how many folders are in $1, its repositories folder, as
// "SESSIONS REPOS".
//
//go:embed splash.sh
var Splash string
