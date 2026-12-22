package core

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/knadh/listmonk/models"
	"github.com/lib/pq"
)

// SendQuotaUse is what the send ledger says about the account's 24-hour sending quota at a moment
// (AXM, LST-127), for the pre-send window. Only counts: no other campaign is named.
type SendQuotaUse struct {
	// At is the moment: now, or the send time of a scheduled campaign.
	At time.Time
	// Used is how many campaign mails the ledger holds in the 24 hours before At.
	Used int
	// Running and RunningLeft are the other campaigns listmonk sends now and what they have left;
	// Cairn and CairnLeft the ones the Cairn sender holds (sending or stopped) and what they have
	// left by their send records (CairnLeft for a send now only).
	Running, RunningLeft int
	Cairn, CairnLeft     int
	// Scheduled and ScheduledPeople are the other campaigns scheduled in listmonk within 24 hours
	// of At, and the people they have left (ScheduledPeople for a scheduled send only).
	Scheduled, ScheduledPeople int
}

// SendQuotaSource reads the quota (an interface so that another source, SES itself, can stand in).
type SendQuotaSource interface {
	SendQuotaUse(ctx context.Context, campID int, at time.Time, scheduled bool, timeout time.Duration) (SendQuotaUse, error)
}

// SendQuotaUse reads the send ledger for campaign campID's pre-send window at the moment at. A send
// now is compared with what the campaigns sending now have left, a scheduled one (scheduled) with
// the people of the campaigns scheduled around it: only that is counted (each is a pass over the
// subscribers of every such campaign). It gives up after timeout.
func (c *Core) SendQuotaUse(ctx context.Context, campID int, at time.Time, scheduled bool, timeout time.Duration) (SendQuotaUse, error) {
	out := SendQuotaUse{At: at}
	tx, err := c.db.BeginTxx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT set_config('statement_timeout', $1, true)`, strconv.FormatInt(timeout.Milliseconds(), 10)); err != nil {
		return out, err
	}
	if err := tx.Stmtx(c.q.AxmSendQuotaUsage).GetContext(ctx, &out.Used, at); err != nil {
		return out, err
	}
	var others struct {
		Running     int           `db:"running"`
		RunningLeft int           `db:"running_left"`
		Cairn       pq.Int64Array `db:"cairn"`
		Scheduled   pq.Int64Array `db:"scheduled"`
	}
	if err := tx.Stmtx(c.q.AxmSendQuotaOthers).GetContext(ctx, &others, campID, models.CairnSendTag, at); err != nil {
		return out, err
	}
	out.Running, out.RunningLeft = others.Running, others.RunningLeft
	out.Cairn, out.Scheduled = len(others.Cairn), len(others.Scheduled)
	if len(others.Cairn) > 0 && !scheduled {
		if err := tx.Stmtx(c.q.AxmSendQuotaLeft).GetContext(ctx, &out.CairnLeft, others.Cairn); err != nil {
			return out, err
		}
	}
	if len(others.Scheduled) > 0 && scheduled {
		if err := tx.Stmtx(c.q.AxmSendQuotaLeft).GetContext(ctx, &out.ScheduledPeople, others.Scheduled); err != nil {
			return out, err
		}
	}
	return out, nil
}
