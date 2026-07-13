package store

import (
	"context"
	"errors"
	"strings"
)

// ReserveConfig is the provisioning/config payload for the national reserve.
type ReserveConfig struct {
	KAPPeriod        string  `json:"kapPeriod"`
	Capacity         int     `json:"capacity"`
	EntitlementValue float64 `json:"entitlementValue"`
	BonusRate        float64 `json:"bonusRate"`
	ResetConsumed    bool    `json:"resetConsumed"`
}

// ReserveCheckAvailability reports whether the reserve can cover requestedCount
// more entitlements for the ΚΑΠ period, and how many remain.
func (s *Store) ReserveCheckAvailability(ctx context.Context, kapPeriod string, requestedCount int) (bool, int, error) {
	_, _, remaining, err := s.ReserveSnapshot(ctx, kapPeriod)
	if err != nil {
		return false, 0, err
	}
	return remaining >= requestedCount, remaining, nil
}

// ReserveCommit draws requestedCount entitlements from the reserve atomically.
func (s *Store) ReserveCommit(ctx context.Context, kapPeriod string, requestedCount int) error {
	ct, err := s.pool.Exec(ctx, `
		UPDATE national_reserve SET consumed = consumed + $2, updated_at = now()
		 WHERE kap_period = $1`, kapPeriod, requestedCount)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return errors.New("national reserve not initialised for period " + kapPeriod)
	}
	return nil
}

// ReserveSnapshot returns the reserve figures: capacity, consumed, remaining.
func (s *Store) ReserveSnapshot(ctx context.Context, kapPeriod string) (capacity, consumed, remaining int, err error) {
	err = s.pool.QueryRow(ctx, `
		SELECT capacity, consumed FROM national_reserve WHERE kap_period = $1`, kapPeriod).
		Scan(&capacity, &consumed)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return 0, 0, 0, errors.New("national reserve not initialised for period " + kapPeriod)
		}
		return 0, 0, 0, err
	}
	return capacity, consumed, capacity - consumed, nil
}

// ReserveEntitlementValue returns the base €/entitlement value carried by the
// reserve for the ΚΑΠ period.
func (s *Store) ReserveEntitlementValue(ctx context.Context, kapPeriod string) (float64, error) {
	var v float64
	err := s.pool.QueryRow(ctx, `
		SELECT entitlement_value FROM national_reserve WHERE kap_period = $1`, kapPeriod).Scan(&v)
	return v, err
}

// ConfigureReserve upserts the reserve parameters for a period (capacity and
// values), optionally resetting the consumed counter. Used by the admin route.
func (s *Store) ConfigureReserve(ctx context.Context, c ReserveConfig) error {
	c.KAPPeriod = strings.TrimSpace(c.KAPPeriod)
	if c.KAPPeriod == "" {
		return errors.New("kapPeriod is required")
	}
	consumedClause := "national_reserve.consumed" // keep existing on conflict
	if c.ResetConsumed {
		consumedClause = "0"
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO national_reserve (kap_period, capacity, consumed, entitlement_value, bonus_rate, updated_at)
		VALUES ($1, $2, 0, $3, $4, now())
		ON CONFLICT (kap_period) DO UPDATE SET
			capacity=EXCLUDED.capacity, entitlement_value=EXCLUDED.entitlement_value,
			bonus_rate=EXCLUDED.bonus_rate, consumed=`+consumedClause+`, updated_at=now()`,
		c.KAPPeriod, c.Capacity, c.EntitlementValue, c.BonusRate)
	return err
}

// seedReserveIfAbsent initialises the reserve for a period if no row exists yet.
func (s *Store) seedReserveIfAbsent(ctx context.Context, kapPeriod string, capacity int, value, bonus float64) (bool, error) {
	ct, err := s.pool.Exec(ctx, `
		INSERT INTO national_reserve (kap_period, capacity, consumed, entitlement_value, bonus_rate)
		VALUES ($1, $2, 0, $3, $4)
		ON CONFLICT (kap_period) DO NOTHING`, kapPeriod, capacity, value, bonus)
	if err != nil {
		return false, err
	}
	return ct.RowsAffected() > 0, nil
}
