package payments

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"superapp/backend/internal/money"
)

type Action string

const (
	ActionAllow Action = "allow"
	ActionHold  Action = "hold"
	ActionBlock Action = "block"
)

type Decision struct {
	Action Action
	Score  float64 // 0 to 1
	Rules  []string
	Model  string
}

// RiskEngine decides whether a confirmed payment may execute. It runs inside the confirm transaction.
// device is the payer's phone (identity.devices) the payment was confirmed from, or uuid.Nil if unknown.
type RiskEngine interface {
	Assess(ctx context.Context, tx pgx.Tx, in *Intent, device uuid.UUID) (Decision, error)
}

// RuleEngine is the Phase 1 rule set. An ML score replaces Score later; the rules stay as guard rails.
type RuleEngine struct {
	HoldAboveMinor int64         // single payments above this go to review
	VelocityWindow time.Duration // look-back window for the velocity rule
	VelocityMax    int           // succeeded payments in the window before new ones are held
	// PostResetHold holds every outgoing payment for this long after the PIN was reset by SMS code.
	// A SIM swap gives an attacker the code; the hold gives the real owner time to notice and call us.
	PostResetHold time.Duration
	// NewDeviceWindow and NewDeviceNewPayeeMax guard against a SIM swap where the attacker also knows
	// the PIN (phished or watched), so no reset is needed. For this long after a phone signs in to an
	// account that already had another phone, payments from it to people and shops the account hadn't
	// paid or been paid by before then are held once together they go over NewDeviceNewPayeeMax.
	// Paying known people works as usual, so a real phone change is barely noticed.
	NewDeviceWindow      time.Duration
	NewDeviceNewPayeeMax money.Money
}

func DefaultRules() RuleEngine {
	return RuleEngine{
		HoldAboveMinor: 5_000_000, // ETB 50,000
		VelocityWindow: 10 * time.Minute,
		VelocityMax:    5,
		PostResetHold:  24 * time.Hour,

		NewDeviceWindow:      24 * time.Hour,
		NewDeviceNewPayeeMax: money.New(100_000, money.ETB), // ETB 1,000
	}
}

func (r RuleEngine) Assess(ctx context.Context, tx pgx.Tx, in *Intent, device uuid.UUID) (Decision, error) {
	d := Decision{Action: ActionAllow, Model: "rules-v1"}
	if r.HoldAboveMinor > 0 && in.Amount.AmountMinor > r.HoldAboveMinor {
		d.Rules = append(d.Rules, "AMOUNT_ABOVE_REVIEW_THRESHOLD")
		d.Score += 0.5
	}
	if r.VelocityMax > 0 {
		var recent int
		err := tx.QueryRow(ctx, `
			SELECT count(*) FROM payments.intents
			WHERE payer_user_id = $1 AND status = 'succeeded' AND kind <> 'topup'
			  AND completed_at > now() - make_interval(secs => $2)`,
			in.PayerID, r.VelocityWindow.Seconds()).Scan(&recent)
		if err != nil {
			return d, err
		}
		if recent >= r.VelocityMax {
			d.Rules = append(d.Rules, "P2P_VELOCITY")
			d.Score += 0.45
		}
	}
	if r.PostResetHold > 0 {
		var resetAt *time.Time
		err := tx.QueryRow(ctx, `SELECT reset_at FROM identity.credentials WHERE user_id = $1`, in.PayerID).Scan(&resetAt)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return d, err
		}
		if resetAt != nil && time.Since(*resetAt) < r.PostResetHold {
			d.Rules = append(d.Rules, "RECENT_PIN_RESET")
			d.Score += 0.4
		}
	}
	if r.NewDeviceWindow > 0 && device != uuid.Nil {
		hold, err := r.newDeviceNewPayee(ctx, tx, in, device)
		if err != nil {
			return d, err
		}
		if hold {
			d.Rules = append(d.Rules, "NEW_DEVICE_NEW_PAYEE")
			d.Score += 0.4
		}
	}
	if len(d.Rules) > 0 {
		d.Action = ActionHold
	}
	if d.Score > 1 {
		d.Score = 1
	}
	return d, nil
}

// knownPayeeSQL is true when the payer ($1) had a succeeded payment with the payee (payee_type $2,
// payee_id $3) before $4: paid them, or, between people, was paid by them. Top-ups don't count.
const knownPayeeSQL = `EXISTS (
	SELECT 1 FROM payments.intents k
	WHERE k.status = 'succeeded' AND k.kind <> 'topup' AND k.completed_at < $4
	  AND ((k.payer_user_id = $1 AND k.payee_type = $2 AND k.payee_id = $3)
	    OR ($2 = 'user' AND k.payer_user_id = $3 AND k.payee_type = 'user' AND k.payee_id = $1)))`

// newDeviceNewPayee reports whether a payment from [device] should be held under the new-phone rule.
func (r RuleEngine) newDeviceNewPayee(ctx context.Context, tx pgx.Tx, in *Intent, device uuid.UUID) (bool, error) {
	// The phone's first sign-in to this account, and whether the account had an earlier phone (a
	// brand-new account's first phone is not a SIM swap).
	var since time.Time
	var hadOther bool
	err := tx.QueryRow(ctx, `
		SELECT d.first_seen_at, EXISTS (SELECT 1 FROM identity.devices o
		                                WHERE o.user_id = d.user_id AND o.id <> d.id AND o.first_seen_at < d.first_seen_at)
		FROM identity.devices d WHERE d.id = $1 AND d.user_id = $2`, device, in.PayerID).Scan(&since, &hadOther)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !hadOther || time.Since(since) >= r.NewDeviceWindow {
		return false, nil
	}
	var known bool
	if err := tx.QueryRow(ctx, `SELECT `+knownPayeeSQL, in.PayerID, in.PayeeType, in.PayeeID, since).Scan(&known); err != nil {
		return false, err
	}
	if known {
		return false, nil
	}
	if in.Amount.Currency != r.NewDeviceNewPayeeMax.Currency {
		return true, nil // the cap is in one currency; anything else to a new payee is reviewed
	}
	// What already went to payees that were new to the account at the time, since this phone came.
	var sent int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(sum(i.amount_minor), 0) FROM payments.intents i
		WHERE i.payer_user_id = $1 AND i.status = 'succeeded' AND i.kind <> 'topup'
		  AND i.completed_at >= $2 AND i.currency = $3
		  AND NOT EXISTS (
			SELECT 1 FROM payments.intents k
			WHERE k.status = 'succeeded' AND k.kind <> 'topup' AND k.completed_at < $2
			  AND ((k.payer_user_id = $1 AND k.payee_type = i.payee_type AND k.payee_id = i.payee_id)
			    OR (i.payee_type = 'user' AND k.payer_user_id = i.payee_id AND k.payee_type = 'user' AND k.payee_id = $1)))`,
		in.PayerID, since, string(in.Amount.Currency)).Scan(&sent); err != nil {
		return false, err
	}
	return sent+in.Amount.AmountMinor > r.NewDeviceNewPayeeMax.AmountMinor, nil
}
