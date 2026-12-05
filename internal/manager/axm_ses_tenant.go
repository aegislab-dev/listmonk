package manager

import (
	"sync/atomic"
	"time"

	"github.com/knadh/listmonk/models"
)

// AXM (LST-108): the switch of the SES tenant header in the sender.
//
// The tenant of a campaign is settled and recorded when it is started (core.SESTenantFor), and read
// back into models.Campaign.AxmSESTenant when the sender picks the campaign up. Whether it is
// attached is decided here, at the moment a worker hands the message to the messenger, and it is
// decided by reading the switch from the database for that very message: a message that waited in the
// queue, on this instance or another, while the switch was turned off goes out without it, and a
// switch that cannot be read counts as off. There is no cached copy that could still say "on" after
// the off has succeeded. The cost is one primary-key read of a settings row per campaign message
// that has a tenant (none for the rest).

// SESTenantReader is what a Store may offer to give the sender its switch. A Store without it never
// attaches a tenant.
type SESTenantReader interface {
	// SESTenantEnabled reads the switch from the database.
	SESTenantEnabled() (bool, error)
}

// sesLogEvery is how often an unreadable switch is logged.
const sesLogEvery = 10 * time.Second

// sesLogged is the time (unix nanoseconds) of the last log line about an unreadable switch.
var sesLogged atomic.Int64

// sesTenantFor is the tenant that goes out with a campaign message handed over now: the campaign's
// confirmed tenant when the switch is on in the database at this moment, else none.
func (m *Manager) sesTenantFor(c *models.Campaign) string {
	if c == nil || c.AxmSESTenant == "" {
		return ""
	}
	r, ok := m.store.(SESTenantReader)
	if !ok {
		return ""
	}
	on, err := r.SESTenantEnabled()
	if err != nil {
		now := time.Now().UnixNano()
		if last := sesLogged.Load(); now-last > int64(sesLogEvery) && sesLogged.CompareAndSwap(last, now) {
			m.log.Printf("cannot read the SES tenant switch, sending without a tenant until it can be read: %v", err)
		}
		return ""
	}
	if !on {
		return ""
	}
	return c.AxmSESTenant
}

// SESTenantAttached is the tenant that would be attached to a message of campaign c handed over
// now. It is the check the worker makes, for tests.
func (m *Manager) SESTenantAttached(c *models.Campaign) string { return m.sesTenantFor(c) }

// sesTenantLog is the part of an error log that names the tenant the message went out with.
func sesTenantLog(tenant string) string {
	if tenant == "" {
		return ""
	}
	return " (SES tenant " + tenant + ")"
}
