package app

import "context"

// LoadRequestRowForTest exposes the internal row for white-box checks from app_test.
func (a *App) LoadRequestRowForTest(ctx context.Context, id string) (reqRow, error) {
	return a.loadRequestRow(ctx, id)
}
