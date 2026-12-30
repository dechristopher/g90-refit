// Package check has what the tests ask most often. Each of these ends the test if the answer is wrong.
package check

import (
	"cmp"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

// That is for anything that has to be true.
func That(t testing.TB, ok bool, format string, args ...any) {
	if !ok {
		t.Helper()
		t.Fatalf(format, args...)
	}
}

func about(what []any) string {
	if len(what) == 0 {
		return ""
	}
	if format, ok := what[0].(string); ok && strings.Contains(format, "%") {
		return fmt.Sprintf(format, what[1:]...) + ": "
	}
	return strings.TrimSuffix(fmt.Sprintln(what...), "\n") + ": "
}

// Equal compares two things of any kind, with everything in them. what: a format and its values, or just some values.
func Equal[T any](t testing.TB, got, want T, what ...any) {
	if !reflect.DeepEqual(got, want) {
		t.Helper()
		t.Fatalf("%sgot %v, want %v", about(what), short(got), short(want))
	}
}

func short(v any) string {
	if s := fmt.Sprintf("%#v", v); len(s) < 400 {
		return s
	}
	return fmt.Sprintf("%.400v...", v)
}

// Near is for numbers that are not exact.
func Near(t testing.TB, got, want, within float64, what ...any) {
	if !(math.Abs(got-want) <= within) { // so NaN is not near anything
		t.Helper()
		t.Fatalf("%sgot %g, want %g within %g", about(what), got, want, within)
	}
}

// Between is from low to high, with both.
func Between[T cmp.Ordered](t testing.TB, got, low, high T, what ...any) {
	if !(got >= low && got <= high) {
		t.Helper()
		t.Fatalf("%sgot %v, want %v to %v", about(what), got, low, high)
	}
}

// Each runs a part of a test beside the others.
func Each(t *testing.T, name any, f func(t *testing.T)) {
	t.Helper()
	t.Run(fmt.Sprint(name), func(t *testing.T) {
		t.Parallel()
		f(t)
	})
}
