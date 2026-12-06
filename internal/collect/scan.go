package collect

import (
	"context"
	"time"

	"github.com/victorlazari/iroost/internal/profile"
	"github.com/victorlazari/iroost/scripts"
)

// ScanTimeout is how long a machine has to answer before it counts as down.
const ScanTimeout = 8 * time.Second

// Runner runs a POSIX sh script on a profile's machine (machine.Host).
type Runner interface {
	Run(ctx context.Context, p profile.Profile, script string, args ...string) (string, error)
}

// Scan asks a profile's machine for its sessions and returns the scan's records (ParseSessions reads them). An
// error means the machine did not answer: no server running is an answer, with no sessions.
func Scan(ctx context.Context, r Runner, p profile.Profile) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, ScanTimeout)
	defer cancel()
	return r.Run(ctx, p, scripts.Scan(), p.Only)
}
