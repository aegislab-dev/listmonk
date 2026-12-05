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
// attached is decided here, at the moment a worker hands the message to the messenger: a message
// that waited in the queue while the switch was turned off goes out without it. Every instance
// reads the switch from the database by itself, so turning it off reaches all of them; an instance
// that cannot read it for longer than sesFresh counts it as off.

// SESTenantReader is what a Store may offer to give the sender its switch. A Store without it never
// attaches a tenant.
type SESTenantReader interface {
	// SESTenantEnabled reads the switch.
	SESTenantEnabled() (bool, error)
}

const (
	// sesRefreshEvery is how often the switch is read; sesFresh how old the last good reading may be.
	sesRefreshEvery = 2 * time.Second
	sesFresh        = 10 * time.Second
)

// sesSwitch is the sender's copy of the switch.
type sesSwitch struct {
	on     atomic.Bool
	readAt atomic.Int64 // unix nanoseconds of the last reading that worked
	// every and fresh are the refresh interval and the age limit (tests make them short).
	every, fresh time.Duration
	// stale is set while the switch is counted as off for being unreadable (for the log).
	stale atomic.Bool
}

// SetSESTenantEnabled sets the sender's copy of the switch to a value just read from the database.
func (m *Manager) SetSESTenantEnabled(on bool) {
	m.ses.on.Store(on)
	m.ses.readAt.Store(time.Now().UnixNano())
}

// sesTenantFor is the tenant that goes out with a campaign message handed over now: the campaign's
// confirmed tenant when the switch is on and was read lately, else none.
func (m *Manager) sesTenantFor(c *models.Campaign) string {
	if c == nil || c.AxmSESTenant == "" || !m.ses.on.Load() {
		return ""
	}
	fresh := m.ses.fresh
	if fresh <= 0 {
		fresh = sesFresh
	}
	if time.Since(time.Unix(0, m.ses.readAt.Load())) > fresh {
		return ""
	}
	return c.AxmSESTenant
}

// SESTenantAttached is the tenant that would be attached to a message of campaign c handed over
// now. It is the check the worker makes, for tests.
func (m *Manager) SESTenantAttached(c *models.Campaign) string { return m.sesTenantFor(c) }

// refreshSESTenant reads the switch once and keeps it (a failed reading keeps the old one, which
// goes stale by itself).
func (m *Manager) refreshSESTenant() {
	r, ok := m.store.(SESTenantReader)
	if !ok {
		return
	}
	on, err := r.SESTenantEnabled()
	if err != nil {
		if m.ses.stale.CompareAndSwap(false, true) {
			m.log.Printf("cannot read the SES tenant switch, sending without a tenant until it can be read: %v", err)
		}
		return
	}
	m.ses.stale.Store(false)
	m.SetSESTenantEnabled(on)
}

// watchSESTenant keeps the switch up to date until the manager closes. It runs on every instance,
// whether or not it holds the sending lock.
func (m *Manager) watchSESTenant() {
	every := m.ses.every
	if every <= 0 {
		every = sesRefreshEvery
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for !m.closing.Load() {
		<-t.C
		m.refreshSESTenant()
	}
}

// sesTenantLog is the part of an error log that names the tenant the message went out with.
func sesTenantLog(tenant string) string {
	if tenant == "" {
		return ""
	}
	return " (SES tenant " + tenant + ")"
}
