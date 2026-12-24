package optimizer

import (
	"sort"
	"testing"

	"github.com/computeralex92/optima/internal/settings"
)

const cImpFixedCMax = 6000.0

// Upstream test_c_imp_fixed.py fixture: cheap night, expensive day, import
// limit leaves room for grid charging in the second half of the night.
func cImpFixedInput() Input {
	charge, discharge := true, false
	fixed := true
	return Input{
		Batteries: []Battery{{
			ChargeFromGrid: &charge, DischargeToGrid: &discharge,
			SMin: f64(0), SMax: f64(9000), SInitial: f64(0),
			CMin: f64(0), CMax: f64(cImpFixedCMax), DMax: f64(6000), PA: f64(0),
			CImpFixed: &fixed,
		}},
		Grid: Grid{PmaxImp: f64(7000)},
		Strategy: Strategy{
			ChargingStrategy:    "charge_before_export",
			DischargingStrategy: "discharge_before_import",
		},
		Series: Series{
			DT: []int{900, 900, 900, 900, 900, 900, 900, 900},
			GT: []float64{250, 250, 1125, 1125, 1500, 1500, 1500, 1500},
			FT: []float64{0, 0, 0, 0, 0, 0, 0, 0},
			PN: []float64{0.1e-3, 0.1e-3, 0.1e-3, 0.1e-3, 0.5e-3, 0.5e-3, 0.5e-3, 0.5e-3},
			PE: []float64{0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3},
		},
		EtaC: f64(1), EtaD: f64(1),
	}
}

// solveCImpFixed returns charging power in W (energy Wh in a 15 minute slot * 4).
func solveCImpFixed(t *testing.T, in Input) []float64 {
	t.Helper()
	res, err := Solve(in, settings.Settings{})
	if err != nil || res.Status != "Optimal" {
		t.Fatalf("solve: %v %s", err, res.Status)
	}
	out := make([]float64, len(res.Batteries[0].ChargingPower))
	for i, c := range res.Batteries[0].ChargingPower {
		out[i] = 4 * c
	}
	return out
}

func TestCImpFixedGridChargingIsOnOrOff(t *testing.T) {
	in := cImpFixedInput()
	in.Batteries[0].CImpFixed = f64b(false)
	continuous := solveCImpFixed(t, in)
	found := false
	for _, c := range continuous {
		if c > 1 && c < cImpFixedCMax-1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("c_imp_fixed=false should allow intermediate power, got %v", continuous)
	}

	onOff := solveCImpFixed(t, cImpFixedInput())
	for i := 0; i < 2; i++ {
		if onOff[i] < cImpFixedCMax-1 || onOff[i] > cImpFixedCMax+1 {
			t.Fatalf("on/off charge %v, want full %v at step %d", onOff, cImpFixedCMax, i)
		}
	}
	for i := 2; i < len(onOff); i++ {
		if onOff[i] > 1 {
			t.Fatalf("on/off charge %v, want zero from step 2", onOff)
		}
	}
}

func TestCImpFixedLastStepFillsBattery(t *testing.T) {
	in := cImpFixedInput()
	in.Batteries[0].SMax = f64(2000)
	in.Batteries[0].EtaC = f64(0.95)
	in.Batteries[0].EtaD = f64(0.95)
	got := solveCImpFixed(t, in)
	sort.Float64s(got)
	approx(t, got[len(got)-2], 4*(2000/0.95-1500), 1)
	approx(t, got[len(got)-1], cImpFixedCMax, 1)
}

func TestCImpFixedLastStepFillsUpToCap(t *testing.T) {
	in := cImpFixedInput()
	in.Batteries[0].SCap = []float64{1700, 1700, 1700, 1700, 1700, 1700, 1700, 1700}
	in.Batteries[0].EtaC = f64(0.95)
	in.Batteries[0].EtaD = f64(0.95)
	got := solveCImpFixed(t, in)
	sort.Float64s(got)
	approx(t, got[len(got)-2], 4*(1700/0.95-1500), 1)
	approx(t, got[len(got)-1], cImpFixedCMax, 1)
}

func TestCImpFixedSurplusChargesAtAnyPower(t *testing.T) {
	in := cImpFixedInput()
	in.Series.FT = []float64{0, 0, 1625, 0, 0, 0, 0, 0}
	in.Series.PN = []float64{0.5e-3, 0.5e-3, 0.5e-3, 0.5e-3, 0.5e-3, 0.5e-3, 0.5e-3, 0.5e-3}
	got := solveCImpFixed(t, in)
	want := []float64{0, 0, 2000, 0, 0, 0, 0, 0}
	for i := range want {
		approx(t, got[i], want[i], 1)
	}
}

func TestCImpFixedGridChargePowerIsCMaxImp(t *testing.T) {
	in := cImpFixedInput()
	in.Batteries[0].CMaxImp = f64(2000)
	got := solveCImpFixed(t, in)
	for i := 0; i < 4; i++ {
		approx(t, got[i], 2000, 1)
	}
}

func TestCImpFixedLaterStepsKeepContinuousCharging(t *testing.T) {
	in := cImpFixedInput()
	ts := &in.Series
	dt := make([]int, 48)
	for i := range dt {
		dt[i] = 900
	}
	ts.DT = append(dt, ts.DT...)
	ts.GT = append(make([]float64, 48), ts.GT...)
	ts.FT = append(make([]float64, 48), ts.FT...)
	prepend := func(prefix float64, vals []float64) []float64 {
		out := make([]float64, 48, 48+len(vals))
		for i := range out {
			out[i] = prefix
		}
		return append(out, vals...)
	}
	ts.PN = prepend(0.5e-3, ts.PN)
	ts.PE = prepend(0.05e-3, ts.PE)
	got := solveCImpFixed(t, in)
	found := false
	for _, c := range got {
		if c > 1 && c < cImpFixedCMax-1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("steps after 12h should allow continuous charging, got %v", got)
	}
}

func TestCImpFixedOwnEfficiency(t *testing.T) {
	in := cImpFixedInput()
	in.Batteries[0].EtaC = f64(0.9)
	in.Batteries[0].EtaD = f64(0.9)
	in.Uncertainty = &Uncertainty{Budget: 4, FtDev: 0.1, GtDev: 0.4}
	got := solveCImpFixed(t, in)
	want := []float64{cImpFixedCMax, cImpFixedCMax, 0, 0}
	for i := range want {
		approx(t, got[i], want[i], 1)
	}
}
