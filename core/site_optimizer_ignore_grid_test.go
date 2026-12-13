package core

import (
	"testing"
	"time"

	"github.com/evcc-io/evcc/api"
	"github.com/evcc-io/evcc/core/loadpoint"
	"github.com/evcc-io/evcc/tariff"
	"github.com/evcc-io/evcc/util"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

// TestLoadpointRequestIgnoreGridCharging (fork) guards that mode now, smart cost and planner
// charging are left out of the request and the vehicle only absorbs surplus
func TestLoadpointRequestIgnoreGridCharging(t *testing.T) {
	if !optimizerIgnoreGridCharging {
		t.Skip("optimizerIgnoreGridCharging disabled")
	}

	site := &Site{log: util.NewLogger("foo")}

	now := time.Now()
	eos := now.Truncate(tariff.SlotDuration).Add(tariff.SlotDuration)
	planTime := eos.Add(5 * tariff.SlotDuration)
	plan := api.Rates{{Start: eos, End: eos.Add(tariff.SlotDuration)}}

	cheap := 0.10
	rates := make(api.Rates, 8)
	for i := range rates {
		rates[i] = api.Rate{Start: eos.Add(time.Duration(i-1) * tariff.SlotDuration), End: eos.Add(time.Duration(i) * tariff.SlotDuration), Value: 0.05}
	}

	for _, tc := range []struct {
		name      string
		mode      api.ChargeMode
		costLimit *float64
		planTime  time.Time
		cMax      float32
	}{
		{"now", api.ModeNow, nil, time.Time{}, 0},
		{"smart cost", api.ModeSmart, &cheap, time.Time{}, 11040},
		{"plan", api.ModeSmart, nil, planTime, 11040},
		{"pv", api.ModePV, nil, time.Time{}, 11040},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			v := api.NewMockVehicle(ctrl)
			v.EXPECT().Capacity().Return(10.0).AnyTimes()
			v.EXPECT().GetTitle().Return("").AnyTimes()

			lp := loadpoint.NewMockAPI(ctrl)
			lp.EXPECT().GetVehicle().Return(v).AnyTimes()
			lp.EXPECT().GetSoc().Return(20.0).AnyTimes()
			lp.EXPECT().EffectiveLimitSoc().Return(100).AnyTimes()
			lp.EXPECT().GetLimitEnergy().Return(0.0).AnyTimes()
			lp.EXPECT().GetChargedEnergy().Return(0.0).AnyTimes()
			lp.EXPECT().GetChargePower().Return(11040.0).AnyTimes()
			lp.EXPECT().GetRemainingEnergy().Return(0.0).AnyTimes()
			lp.EXPECT().GetTitle().Return("lp").AnyTimes()
			lp.EXPECT().EffectiveMinPower().Return(4140.0).AnyTimes()
			lp.EXPECT().EffectiveMaxPower().Return(11040.0).AnyTimes()
			lp.EXPECT().GetMode().Return(tc.mode).AnyTimes()
			lp.EXPECT().GetAlwaysCharge().Return(api.AlwaysChargeOff).AnyTimes()
			lp.EXPECT().GetStatus().Return(api.StatusC).AnyTimes()
			lp.EXPECT().GetSmartCostLimit().Return(tc.costLimit).AnyTimes()
			lp.EXPECT().GetSocPlanGoals().Return(nil).AnyTimes()
			lp.EXPECT().EffectivePlanTime().Return(tc.planTime).AnyTimes()
			lp.EXPECT().GetPlanGoal().Return(5.0, false).AnyTimes()
			lp.EXPECT().GetPlanRemainingEnergy().Return(5.0).AnyTimes()
			lp.EXPECT().GetPlanRequiredDuration(5.0, 11040.0).Return(30 * time.Minute).AnyTimes()
			lp.EXPECT().EffectivePlanStrategy().Return(api.PlanStrategy{}).AnyTimes()
			lp.EXPECT().GetPlan(planTime, 30*time.Minute, time.Duration(0), false).Return(plan).AnyTimes()

			req, _ := site.loadpointRequest(lp, 8, tariff.SlotDuration, rates)

			assert.Equal(t, tc.cMax, req.CMax, "cMax")
			assert.False(t, req.ChargeFromGrid, "surplus only")
			assert.Empty(t, req.PDemand, "no fixed demand")
			assert.Nil(t, req.SCap)
		})
	}
}
