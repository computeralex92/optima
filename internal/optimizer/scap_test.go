package optimizer

import (
	"math"
	"testing"

	"github.com/computeralex92/optima/internal/settings"
)

// s_cap fixtures from the upstream test_s_cap.py: cheap early, expensive late,
// so without the cap the vehicle charges as soon as it can.
const (
	scapEta     = 0.95
	scapGoal    = 30000.0
	scapGoalAt  = 6
	scapCMax    = 11000.0
	scapWindow  = scapCMax * scapEta
	scapCap     = scapGoal - scapWindow
	scapInitial = 10000.0
)

func scapInput(cap, sInitial float64) Input {
	sCap := make([]float64, 8)
	sGoal := make([]float64, 8)
	sGoal[scapGoalAt] = scapGoal
	if cap > 0 {
		sCap[scapGoalAt-1] = cap
	}
	charge := true
	eta := scapEta
	return Input{
		Batteries: []Battery{{
			ChargeFromGrid: &charge,
			SMin:           f64(0), SMax: f64(40000), SInitial: f64(sInitial),
			CMin: f64(0), CMax: f64(scapCMax), DMax: f64(0), PA: f64(0.1e-3),
			SGoal: sGoal, SCap: sCap,
		}},
		Series: Series{
			DT: []int{3600, 3600, 3600, 3600, 3600, 3600, 3600, 3600},
			GT: []float64{500, 500, 500, 500, 500, 500, 500, 500},
			FT: []float64{0, 0, 0, 0, 0, 0, 0, 0},
			PN: []float64{0.1e-3, 0.1e-3, 0.1e-3, 0.1e-3, 0.3e-3, 0.3e-3, 0.3e-3, 0.3e-3},
			PE: []float64{0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3},
		},
		EtaC: &eta, EtaD: &eta,
	}
}

func solveScap(t *testing.T, in Input) (charge, soc []float64) {
	t.Helper()
	res, err := Solve(in, settings.Settings{})
	if err != nil || res.Status != "Optimal" {
		t.Fatalf("solve: %v %s", err, res.Status)
	}
	return res.Batteries[0].ChargingPower, res.Batteries[0].StateOfCharge
}

func near(got, want float64) bool { return math.Abs(got-want) <= 1 }

func TestNoSCapChargesEarly(t *testing.T) {
	// no cap still goes through the model: the goal slot itself stays idle
	charge, soc := solveScap(t, scapInput(0, scapInitial))
	if !near(charge[scapGoalAt], 0) || soc[scapGoalAt] < scapGoal-1 {
		t.Fatalf("charge %v soc %v", charge[scapGoalAt], soc[scapGoalAt])
	}
}

func TestSCapHoldsTheWindowBack(t *testing.T) {
	charge, soc := solveScap(t, scapInput(scapCap, scapInitial))
	if !near(soc[scapGoalAt-1], scapCap) {
		t.Fatalf("soc before goal %v, want cap %v", soc[scapGoalAt-1], scapCap)
	}
	if !near(charge[scapGoalAt], scapCMax) || !near(soc[scapGoalAt], scapGoal) {
		t.Fatalf("rest charge %v soc %v", charge[scapGoalAt], soc[scapGoalAt])
	}
}

func TestSCapBelowInitialIsKept(t *testing.T) {
	// a state already above the cap is not pushed down: the penalty is soft
	charge, soc := solveScap(t, scapInput(5000, scapInitial))
	if !near(soc[scapGoalAt-1], scapInitial) {
		t.Fatalf("soc before goal %v, want initial %v", soc[scapGoalAt-1], scapInitial)
	}
	if !near(charge[scapGoalAt], scapCMax) {
		t.Fatalf("rest charge %v, want %v", charge[scapGoalAt], scapCMax)
	}
}

func TestSCapEndsWithItsStep(t *testing.T) {
	in := scapInput(scapCap, scapInitial)
	in.Batteries[0].SGoal[7] = 38000
	_, soc := solveScap(t, in)
	if !near(soc[scapGoalAt-1], scapCap) || !near(soc[7], 38000) {
		t.Fatalf("soc %v", soc)
	}
}

func TestValidateRejectsBadSCap(t *testing.T) {
	in := scapInput(scapCap, scapInitial)
	in.Batteries[0].SCap = in.Batteries[0].SCap[:7]
	if err := in.Validate(); err == nil {
		t.Fatal("short s_cap must be rejected")
	}

	in = scapInput(scapCap, scapInitial)
	in.Batteries[0].SCap[0] = -1
	if err := in.Validate(); err == nil {
		t.Fatal("negative s_cap must be rejected")
	}
}
