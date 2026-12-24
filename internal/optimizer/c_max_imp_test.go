package optimizer

import (
	"math"
	"testing"

	"github.com/computeralex92/optima/internal/settings"
)

// Upstream test_c_max_imp.py fixtures: cheap import early, expensive late.
const (
	cmiT       = 4
	cmiCMax    = 10000.0
	cmiCMaxImp = 3000.0
)

func cMaxImpInput() Input {
	charge, discharge := true, false
	return Input{
		Batteries: []Battery{{
			ChargeFromGrid: &charge, DischargeToGrid: &discharge,
			SMin: f64(0), SMax: f64(40000), SInitial: f64(0),
			CMin: f64(0), CMax: f64(cmiCMax), DMax: f64(10000), PA: f64(0.3e-3),
		}},
		Series: Series{
			DT: []int{3600, 3600, 3600, 3600},
			GT: []float64{500, 500, 500, 500},
			FT: []float64{0, 0, 0, 0},
			PN: []float64{0.1e-3, 0.1e-3, 0.5e-3, 0.5e-3},
			PE: []float64{0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3},
		},
		EtaC: f64(0.95), EtaD: f64(0.95),
	}
}

func withCMaxImp(in Input, v *float64) Input {
	in.Batteries[0].CMaxImp = v
	return in
}

func solveCharge(t *testing.T, in Input) []float64 {
	t.Helper()
	res, err := Solve(in, settings.Settings{})
	if err != nil || res.Status != "Optimal" {
		t.Fatalf("solve: %v %s", err, res.Status)
	}
	return res.Batteries[0].ChargingPower
}

func approx(t *testing.T, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("got %v, want %v (tol %v)", got, want, tol)
	}
}

func TestCMaxImpWithoutCapChargesAtCMax(t *testing.T) {
	charge := solveCharge(t, cMaxImpInput())
	approx(t, charge[0], cmiCMax, 1)
}

func TestCMaxImpCapsGridCharging(t *testing.T) {
	charge := solveCharge(t, withCMaxImp(cMaxImpInput(), f64(cmiCMaxImp)))
	approx(t, maxFloat(charge), cmiCMaxImp, 1)
}

func TestCMaxImpKeepsCMaxForSurplus(t *testing.T) {
	in := withCMaxImp(cMaxImpInput(), f64(cmiCMaxImp))
	in.Series.FT[0] = 12000
	charge := solveCharge(t, in)
	approx(t, charge[0], cmiCMax, 1)
	if maxFloat(charge[1:]) > cmiCMaxImp+1 {
		t.Fatalf("later charge %v exceeds cap", charge[1:])
	}
}

func TestCMaxImpHoldsUnderImportLimit(t *testing.T) {
	for _, grid := range []Grid{
		{PmaxImp: f64(0)},
		{PmaxImp: f64(0), PrcPExcImp: f64(1e-6)},
	} {
		in := withCMaxImp(cMaxImpInput(), f64(cmiCMaxImp))
		in.Grid = grid
		charge := solveCharge(t, in)
		if maxFloat(charge) > cmiCMaxImp+1 {
			t.Fatalf("grid %+v: charge %v exceeds cap", grid, charge)
		}
	}
}

func TestCMaxImpDemandPullsSurplus(t *testing.T) {
	in := withCMaxImp(cMaxImpInput(), f64(cmiCMaxImp))
	in.Batteries[0].PA = f64(0)
	in.Batteries[0].PDemand = []float64{cmiCMax, 0, 0, 0}
	in.Series.FT[0] = 12000
	in.Series.PN = []float64{0.5e-3, 0.5e-3, 0.5e-3, 0.5e-3}
	in.Series.PE = []float64{0.4e-3, 0.4e-3, 0.4e-3, 0.4e-3}
	charge := solveCharge(t, in)
	approx(t, charge[0], cmiCMax, 1)
}

func TestCMaxImpAboveCMaxIgnored(t *testing.T) {
	charge := solveCharge(t, withCMaxImp(cMaxImpInput(), f64(2*cmiCMax)))
	approx(t, charge[0], cmiCMax, 1)
}

func TestCMaxImpSurplusWithUncertainty(t *testing.T) {
	in := withCMaxImp(cMaxImpInput(), f64(cmiCMaxImp))
	in.Series.FT[0] = 12000
	in.Uncertainty = &Uncertainty{FtDev: 0.3, GtDev: 0.2, Budget: 2}
	charge := solveCharge(t, in)
	approx(t, charge[0], cmiCMax, 1)
}

func TestCMaxImpAddsSurplusToGridShare(t *testing.T) {
	in := withCMaxImp(cMaxImpInput(), f64(cmiCMaxImp))
	in.Series.FT[0] = 2500
	charge := solveCharge(t, in)
	approx(t, charge[0], cmiCMaxImp+2000, 1)
	if maxFloat(charge[1:]) > cmiCMaxImp+1 {
		t.Fatalf("later charge %v exceeds cap", charge[1:])
	}
}

func TestCMaxImpBatteriesShareSurplus(t *testing.T) {
	in := withCMaxImp(cMaxImpInput(), f64(cmiCMaxImp))
	in.Series.FT[0] = 2500
	in.Batteries = append(in.Batteries, in.Batteries[0])
	res, err := Solve(in, settings.Settings{})
	if err != nil || res.Status != "Optimal" {
		t.Fatalf("solve: %v %s", err, res.Status)
	}
	total := res.Batteries[0].ChargingPower[0] + res.Batteries[1].ChargingPower[0]
	approx(t, total, 2*cmiCMaxImp+2000, 1)
}

func TestCMaxImpOnlyCapsItsOwnBattery(t *testing.T) {
	in := withCMaxImp(cMaxImpInput(), f64(cmiCMaxImp))
	in.Batteries = append(in.Batteries, cMaxImpInput().Batteries[0])
	res, err := Solve(in, settings.Settings{})
	if err != nil || res.Status != "Optimal" {
		t.Fatalf("solve: %v %s", err, res.Status)
	}
	if maxFloat(res.Batteries[0].ChargingPower) > cmiCMaxImp+1 {
		t.Fatalf("capped charge %v exceeds cap", res.Batteries[0].ChargingPower)
	}
	approx(t, maxFloat(res.Batteries[1].ChargingPower), cmiCMax, 1)
}

func TestCMaxImpIgnoredWithoutChargeFromGrid(t *testing.T) {
	in := withCMaxImp(cMaxImpInput(), f64(cmiCMaxImp))
	in.Batteries[0].ChargeFromGrid = f64b(false)
	in.Series.FT[0] = 12000
	charge := solveCharge(t, in)
	approx(t, charge[0], cmiCMax, 1)
}

func TestValidateRejectsCMaxImpBelowCMin(t *testing.T) {
	in := withCMaxImp(cMaxImpInput(), f64(cmiCMaxImp))
	in.Batteries[0].CMin = f64(4000)
	err := in.Validate()
	ve, ok := err.(*ValidationError)
	if !ok || ve.Details["batteries.0.c_min"] == "" {
		t.Fatalf("want batteries.0.c_min detail, got %v", err)
	}
}

func TestValidateRejectsBadBatteryLimits(t *testing.T) {
	in := cMaxImpInput()
	in.Batteries[0].CMin = f64(12000)
	if err := in.Validate(); err == nil {
		t.Fatal("c_min above c_max must be rejected")
	}
}

func f64b(v bool) *bool { return &v }
