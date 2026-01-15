package reporting

import (
	"context"
	"time"
)

type UserContext struct {
	ID        string
	Email     string
	FirstName string
	LastName  string
	SignupAt  time.Time
}

type userContextKey struct{}

func WithUserContext(ctx context.Context, user UserContext) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

func UserContextFrom(ctx context.Context) (UserContext, bool) {
	user, ok := ctx.Value(userContextKey{}).(UserContext)
	return user, ok
}

func UserIDFromContext(ctx context.Context) (string, bool) {
	user, ok := UserContextFrom(ctx)
	if !ok || user.ID == "" {
		return "", false
	}
	return user.ID, true
}
