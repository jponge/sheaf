package cli

import (
	"bytes"
	"strings"
	"testing"
)

// The advice of the emergency stop is printed even when closing the force
// channel ends the operation it is about (whose release unregisters it).
func TestEmergencyStopKeepsNotesOfOperationsEndedByForce(t *testing.T) {
	t.Parallel()
	ctl := newInterruptCtl()
	var errw bytes.Buffer
	ctl.errw = &errw
	ctl.killAll = func() int { return 0 }
	ctl.exit = func(int) {}
	done := ctl.during(noteFastForward)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		<-ctl.force // the forced operation returns and releases its note
		done()
	}()
	ctl.release = func() { <-ended } // the stop waits for the program to end
	ctl.emergencyStop()
	if !strings.Contains(errw.String(), noteFastForward) {
		t.Errorf("emergency stop message lacks the advice:\n%s", errw.String())
	}
}
