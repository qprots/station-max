package callapp

import (
	"context"
	"fmt"
	"strings"
)

type reporterKey struct{}

func WithReporter(ctx context.Context, fn func(string)) context.Context {
	return context.WithValue(ctx, reporterKey{}, fn)
}
func emit(ctx context.Context, args ...any) {
	line := strings.TrimSpace(fmt.Sprintln(args...))
	if fn, ok := ctx.Value(reporterKey{}).(func(string)); ok {
		fn(line)
	} else {
		fmt.Println(line)
	}
}

type configKey struct{}

func WithConfig(ctx context.Context, b []byte) context.Context {
	return context.WithValue(ctx, configKey{}, append([]byte(nil), b...))
}
