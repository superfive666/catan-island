package store

import "context"

// ExecForTest runs a portable statement (rebound for the dialect); for schema tests only.
func ExecForTest(ctx context.Context, s *Store, q string, args ...any) error {
	rows, err := s.query(ctx, q, args...)
	if err != nil {
		return err
	}
	return rows.Close()
}

// AnalyticsExecForTest runs a statement through the analytics handle's read-only transaction.
func AnalyticsExecForTest(ctx context.Context, a *Analytics, q string, args ...any) error {
	return a.read(ctx, func(c conn) error {
		_, err := c.exec(ctx, q, args...)
		return err
	})
}

// CountForTest runs a portable COUNT query.
func CountForTest(ctx context.Context, s *Store, q string, args ...any) int {
	var n int
	_ = s.queryRow(ctx, q, args...).Scan(&n)
	return n
}
