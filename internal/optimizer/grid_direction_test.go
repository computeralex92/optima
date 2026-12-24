package optimizer

import (
	"testing"

	"github.com/computeralex92/optima/internal/settings"
)

// Upstream test_limit_excess_direction.py: limit-excess flows must follow the
// grid flow direction, otherwise they bypass the battery grid permissions.
func gridDirectionInput(chargeFromGrid bool, sInitial, pa float64) Input {
	return Input{
		Batteries: []Battery{{
			ChargeFromGrid: f64b(chargeFromGrid), DischargeToGrid: f64b(false),
			SMin: f64(0), SMax: f64(40000), SInitial: f64(sInitial),
			CMin: f64(0), CMax: f64(10000), DMax: f64(10000), PA: f64(pa),
		}},
		Series: Series{
			DT: []int{3600, 3600, 3600, 3600},
			GT: []float64{500, 500, 500, 500},
			FT: []float64{0, 0, 0, 0},
			PN: []float64{0.1e-3, 0.1e-3, 0.1e-3, 0.1e-3},
			PE: []float64{0.05e-3, 0.05e-3, 0.05e-3, 0.05e-3},
		},
		EtaC: f64(0.95), EtaD: f64(0.95),
	}
}

func TestImportExcessDoesNotBypassChargeFromGrid(t *testing.T) {
	for _, grid := range []Grid{
		{PmaxImp: f64(0), PrcPExcImp: f64(1e-6)},
		{PmaxImp: f64(0)},
		{PmaxImp: f64(100), PrcPExcImp: f64(1e-6)},
		{PmaxImp: f64(100)},
	} {
		in := gridDirectionInput(false, 0, 0.3e-3)
		in.Grid = grid
		res, err := Solve(in, settings.Settings{})
		if err != nil || res.Status != "Optimal" {
			t.Fatalf("grid %+v: solve: %v %s", grid, err, res.Status)
		}
		if max := maxFloat(res.Batteries[0].ChargingPower); max > 1 {
			t.Fatalf("grid %+v: charging %v bypassed charge_from_grid=false", grid, res.Batteries[0].ChargingPower)
		}
	}
}

func TestExportExcessDoesNotBypassDischargeToGrid(t *testing.T) {
	for _, grid := range []Grid{
		{PmaxExp: f64(0)},
		{PmaxExp: f64(100)},
	} {
		in := gridDirectionInput(false, 30000, 0.01e-3)
		in.Series.PN = []float64{0.3e-3, 0.3e-3, 0.3e-3, 0.3e-3}
		in.Series.PE = []float64{0.3e-3, 0.3e-3, 0.3e-3, 0.3e-3}
		in.Grid = grid
		res, err := Solve(in, settings.Settings{})
		if err != nil || res.Status != "Optimal" {
			t.Fatalf("grid %+v: solve: %v %s", grid, err, res.Status)
		}
		if max := maxFloat(res.Batteries[0].DischargingPower); max > 501 {
			t.Fatalf("grid %+v: discharging %v bypassed discharge_to_grid=false", grid, res.Batteries[0].DischargingPower)
		}
	}
}

func TestValidateAllowsExplicitEmptyBatteries(t *testing.T) {
	in := Input{
		Batteries: []Battery{},
		Series: Series{
			DT: []int{3600}, GT: []float64{500}, FT: []float64{0},
			PN: []float64{0.0003}, PE: []float64{0.00005},
		},
	}
	if err := in.Validate(); err != nil {
		t.Fatalf("explicit empty batteries must be valid: %v", err)
	}
	res, err := Solve(in, settings.Settings{})
	if err != nil || res.Status != "Optimal" {
		t.Fatalf("solve: %v %s", err, res.Status)
	}
	if len(res.Batteries) != 0 {
		t.Fatalf("batteries = %v, want empty", res.Batteries)
	}
}
