package optimizer

import (
	"testing"

	"github.com/computeralex92/optima/internal/settings"
)

// Upstream test_battery_eta.py fixture: a vehicle that cannot discharge has to
// reach a goal in the last of two steps.
const batteryEtaGoal = 2000.0

func batteryEtaInput() Input {
	charge, discharge := true, false
	return Input{
		Batteries: []Battery{{
			ChargeFromGrid: &charge, DischargeToGrid: &discharge,
			SMin: f64(0), SMax: f64(10000), SInitial: f64(0),
			SGoal: []float64{0, batteryEtaGoal},
			CMin:  f64(0), CMax: f64(11000), DMax: f64(0), PA: f64(0),
		}},
		Series: Series{
			DT: []int{3600, 3600},
			GT: []float64{0, 0}, FT: []float64{0, 0},
			PN: []float64{0.3e-3, 0.3e-3}, PE: []float64{0, 0},
		},
		EtaC: f64(0.9), EtaD: f64(0.9),
	}
}

func chargedEnergy(t *testing.T, in Input) float64 {
	t.Helper()
	res, err := Solve(in, settings.Settings{})
	if err != nil || res.Status != "Optimal" {
		t.Fatalf("solve: %v %s", err, res.Status)
	}
	sum := 0.0
	for _, c := range res.Batteries[0].ChargingPower {
		sum += c
	}
	return sum
}

func TestBatteryEtaDefaultsToRequest(t *testing.T) {
	approx(t, chargedEnergy(t, batteryEtaInput()), batteryEtaGoal/0.9, 1)
}

func TestBatteryEtaOverridesRequest(t *testing.T) {
	in := batteryEtaInput()
	in.Batteries[0].EtaC = f64(1)
	approx(t, chargedEnergy(t, in), batteryEtaGoal, 1)
}

func TestValidateRejectsBadBatteryEta(t *testing.T) {
	for _, field := range []string{"eta_c", "eta_d"} {
		for _, value := range []float64{0, 1.1} {
			in := batteryEtaInput()
			if field == "eta_c" {
				in.Batteries[0].EtaC = f64(value)
			} else {
				in.Batteries[0].EtaD = f64(value)
			}
			err := in.Validate()
			ve, ok := err.(*ValidationError)
			if !ok {
				t.Fatalf("%s=%v: want validation error, got %v", field, value, err)
			}
			key := "batteries.0." + field
			if len(ve.Details) != 1 || ve.Details[key] == "" {
				t.Fatalf("%s=%v: want only %s detail, got %v", field, value, key, ve.Details)
			}
		}
	}
}
