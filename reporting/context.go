package reporting

import "context"

type periodContextKey struct{}

func WithPeriod(ctx context.Context, period Period) context.Context {
	return context.WithValue(ctx, periodContextKey{}, period)
}

func PeriodFrom(ctx context.Context) (Period, bool) {
	period, ok := ctx.Value(periodContextKey{}).(Period)
	return period, ok
}
