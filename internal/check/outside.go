package check

import (
	"fmt"
	"testing"
)

// Outside runs something that needs a test, without one: a command can use the simulated radio, too. What would end a test is its error.
func Outside(f func(t testing.TB)) (err error) {
	o := &outside{}
	defer func() {
		for n := len(o.atEnd) - 1; n >= 0; n-- {
			o.atEnd[n]()
		}
		switch end := recover().(type) {
		case nil:
		case ended:
			err = fmt.Errorf("%s", string(end))
		default:
			panic(end)
		}
	}()
	f(o)
	if o.wrong != "" {
		return fmt.Errorf("%s", o.wrong)
	}
	return nil
}

type ended string

// outside has what the simulated radio calls of a testing.TB. All else is nil.
type outside struct {
	testing.TB
	atEnd []func()
	wrong string
}

func (o *outside) Helper()                           {}
func (o *outside) Cleanup(f func())                  { o.atEnd = append(o.atEnd, f) }
func (o *outside) Errorf(format string, args ...any) { o.wrong = fmt.Sprintf(format, args...) }
func (o *outside) Fatal(args ...any)                 { panic(ended(fmt.Sprintln(args...))) }
func (o *outside) Fatalf(format string, args ...any) { panic(ended(fmt.Sprintf(format, args...))) }
