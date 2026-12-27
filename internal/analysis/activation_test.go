package analysis

import (
	"testing"
	"time"
)

func summaryOf(t *testing.T, a *Analyzer, id string) DeviceSummary {
	t.Helper()
	d, ok := a.Device(id)
	if !ok {
		t.Fatalf("device %s not found", id)
	}
	return d.DeviceSummary
}

func TestDeviceSeenJoiningIsOTAA(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 10, joinRequest(euiA, 1)))
	if got := summaryOf(t, a, "eui-"+euiA).Activation; got != ActivationOTAA {
		t.Errorf("activation = %q, want %q: only OTAA devices send Join-Requests", got, ActivationOTAA)
	}
}

func TestSessionActivationIsUnknownWithoutEvidence(t *testing.T) {
	a := New()
	for i := 0; i < 5; i++ {
		a.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8+i, 7, dataUp("26011bda", uint16(40+i), 4)))
	}
	s := summaryOf(t, a, "addr-26011bda")
	if s.Activation != ActivationUnknown {
		t.Errorf("activation = %q, want %q", s.Activation, ActivationUnknown)
	}
	if s.FCntFirst != 40 || s.FCntRestarts != 0 {
		t.Errorf("first FCnt = %d, restarts = %d, want 40 and 0", s.FCntFirst, s.FCntRestarts)
	}
}

func TestCounterRestartOnTheSameAddressMarksABPLikely(t *testing.T) {
	// LoRaWAN 1.0.2 4.3.1.5: a reset of a personalized device sets the frame
	// counter back to 0. The DevAddr stays, because it is stored in the device.
	a := New()
	for i, fcnt := range []uint16{100, 101, 102, 0, 1, 2} {
		a.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8+i, 7, dataUp("26011bda", fcnt, 4)))
	}
	s := summaryOf(t, a, "addr-26011bda")
	if s.Activation != ActivationABPLikely || s.FCntRestarts != 1 {
		t.Errorf("activation = %q, restarts = %d, want %q and 1", s.Activation, s.FCntRestarts, ActivationABPLikely)
	}
}

func TestCounterRolloverOrSmallStepBackIsNotARestart(t *testing.T) {
	a := New()
	for i, fcnt := range []uint16{65530, 65534, 1, 2, 9, 8, 30, 20} {
		a.Observe(pkt(t0.Add(time.Duration(i)*time.Minute), 8+i, 7, dataUp("26011bda", fcnt, 4)))
	}
	s := summaryOf(t, a, "addr-26011bda")
	if s.Activation != ActivationUnknown || s.FCntRestarts != 0 {
		t.Errorf("activation = %q, restarts = %d, want %q and 0", s.Activation, s.FCntRestarts, ActivationUnknown)
	}
}

func TestQueryFiltersByActivation(t *testing.T) {
	a := New()
	a.Observe(pkt(t0, 8, 10, joinRequest(euiA, 1)))
	a.Observe(pkt(t0.Add(time.Minute), 8, 7, dataUp("26011bda", 7, 4)))
	for i, fcnt := range []uint16{100, 0} {
		a.Observe(pkt(t0.Add(time.Duration(2+i)*time.Minute), 8+i, 7, dataUp("26011bdb", fcnt, 4)))
	}
	for activation, want := range map[string]string{
		ActivationOTAA:      "eui-" + euiA,
		ActivationABPLikely: "addr-26011bdb",
		ActivationUnknown:   "addr-26011bda",
	} {
		devs, total := a.Query(DeviceQuery{Activation: activation})
		if total != 1 || devs[0].ID != want {
			t.Errorf("activation=%s: total %d, %+v, want only %s", activation, total, devs, want)
		}
	}
}
