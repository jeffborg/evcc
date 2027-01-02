package core

import (
	"math"
	"time"

	"github.com/evcc-io/evcc/api"
)

// fork: planner and smart cost soft stop, enabled by the loadpoint's planSoftStopBand (> 0)
//
// The planner starts and stops strictly on its slots. When planner or smart cost charging
// ends while the current price is still within the band of its reference price- the most
// expensive slot of the plan or the smart cost limit- charging is not stopped hard. Instead
// the pv timer is reset so smart mode drops to min current and runs its disable countdown
// (Disable.Delay). Re-activated charging returns to full power, a price above the band or
// an undefined tariff window (demand window) stops immediately. The end of the plan's final
// slot always stops hard: there is no later slot to bridge to.

// softStopSource is the charging a soft stop follows on
type softStopSource int

const (
	softStopNone softStopSource = iota
	softStopPlan
	softStopSmartCost
)

// planMaxPrice returns the highest slot price of the plan
func planMaxPrice(plan api.Rates) float64 {
	res := math.Inf(-1)
	for _, slot := range plan {
		res = max(res, slot.Value)
	}
	return res
}

// planHasLaterSlot reports whether the plan continues at or after the end of the active slot
func planHasLaterSlot(active api.Rate, plan api.Rates) bool {
	for _, slot := range plan {
		if !slot.Start.Before(active.End) {
			return true
		}
	}
	return false
}

// planSoftStopEnabled reports whether the plan soft stop is configured. Otherwise
// the planner keeps upstream's start/stop behaviour.
func (lp *Loadpoint) planSoftStopEnabled() bool {
	return lp.PlanSoftStopBand > 0
}

// planSoftStopWithin reports whether the rate at t is within the relative band above ref.
// Missing rates (no tariff or an undefined demand window) are never within the band.
func planSoftStopWithin(rates api.Rates, t time.Time, ref, band float64) bool {
	if band <= 0 || math.IsInf(ref, 0) || math.IsNaN(ref) {
		return false
	}

	rate, err := rates.At(t)
	if err != nil {
		return false
	}

	return rate.Value <= ref+band*math.Abs(ref)
}

// planPending reports whether the charging plan still requires charging
func (lp *Loadpoint) planPending() bool {
	if lp.EffectivePlanTime().IsZero() {
		return false
	}

	goal, _ := lp.GetPlanGoal()
	return lp.GetPlanRequiredDuration(goal, lp.EffectiveMaxPower()) > 0
}

// softStopRef returns the reference price of the source, NaN if there is none
func (lp *Loadpoint) softStopRef(src softStopSource) float64 {
	switch src {
	case softStopPlan:
		return lp.planRefPrice
	case softStopSmartCost:
		if limit := lp.GetSmartCostLimit(); limit != nil {
			return *limit
		}
	}
	return math.NaN()
}

// softStopPending reports whether the source still has charging to do
func (lp *Loadpoint) softStopPending(src softStopSource) bool {
	switch src {
	case softStopPlan:
		return lp.planPending()
	case softStopSmartCost:
		// session and vehicle limits stop in Update before smart mode is reached
		return true
	}
	return false
}

// planSoftStopCharging records the source that charged this cycle, softStopNone for
// charging a soft stop does not apply to (e.g. min soc)
func (lp *Loadpoint) planSoftStopCharging(src softStopSource) {
	lp.planCharging = src
	lp.planSoftStop = softStopNone
}

// planSoftStopUpdate runs on cycles without planner, smart cost or min soc charging. When
// planner or smart cost charging has just ended it decides between soft stop (pv disable
// countdown at min current) and hard stop (elapsed pv timer), and escalates a running
// soft stop to a hard stop once it is no longer justified.
func (lp *Loadpoint) planSoftStopUpdate(mode api.ChargeMode, rates api.Rates) {
	charging := lp.planCharging
	lp.planCharging = softStopNone

	within := func(src softStopSource) bool {
		return planSoftStopWithin(rates, lp.clock.Now(), lp.softStopRef(src), lp.PlanSoftStopBand)
	}

	switch {
	case charging == softStopNone && lp.planSoftStop == softStopNone:

	case charging != softStopNone && !lp.planSoftStopEnabled():
		// upstream behaviour: the elapsed pv timer stops immediately

	case charging == softStopPlan && lp.planFinalSlot:
		lp.log.DEBUG.Println("plan: final slot ended- hard stop")

	case charging != softStopNone:
		if mode == api.ModeSmart && lp.enabled && within(charging) && lp.softStopPending(charging) {
			lp.log.DEBUG.Printf("%s: soft stop- price within %.0f%% of %.3f, continuing at min current until pv disable delay", charging, lp.PlanSoftStopBand*100, lp.softStopRef(charging))
			lp.planSoftStop = charging
			lp.resetPVTimer()
			return
		}

		lp.log.DEBUG.Printf("%s: hard stop", charging)

	default:
		src := lp.planSoftStop
		switch {
		case mode != api.ModeSmart || !lp.enabled:
			// mode changed or pv disable countdown finished
			lp.planSoftStop = softStopNone

		case !within(src) || !lp.softStopPending(src):
			lp.log.DEBUG.Printf("%s: soft stop no longer justified- stopping", src)
			lp.planSoftStop = softStopNone
			lp.elapsePVTimer()
		}
	}
}

func (src softStopSource) String() string {
	switch src {
	case softStopPlan:
		return "plan"
	case softStopSmartCost:
		return "smart cost"
	}
	return "none"
}
