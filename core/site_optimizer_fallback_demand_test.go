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

// fork: vehicle demand is zeroed in planner gaps priced at the fallback rate
func TestZeroDemandAtFallbackRate(t *testing.T) {
	rates := api.Rates{{Value: 0.10}, {Value: plannerRateFallback}, {Value: 25}, {Value: 0.30}}
	demand := []float32{1, 2, 3, 4, 5}

	zeroDemandAtFallbackRate(demand, rates)
	assert.Equal(t, []float32{1, 0, 0, 4, 5}, demand)

	zeroDemandAtFallbackRate(nil, rates) // no demand
}

func TestLoadpointRequestFallbackRateDemand(t *testing.T) {
	site := &Site{log: util.NewLogger("foo")}
	ctrl := gomock.NewController(t)

	v := api.NewMockVehicle(ctrl)
	v.EXPECT().Capacity().Return(50.0).AnyTimes()
	v.EXPECT().GetTitle().Return("").AnyTimes()

	lp := loadpoint.NewMockAPI(ctrl)
	lp.EXPECT().GetVehicle().Return(v).AnyTimes()
	lp.EXPECT().GetSoc().Return(20.0).AnyTimes()
	lp.EXPECT().EffectiveLimitSoc().Return(100).AnyTimes()
	lp.EXPECT().GetLimitEnergy().Return(0.0).AnyTimes()
	lp.EXPECT().GetChargedEnergy().Return(0.0).AnyTimes()
	lp.EXPECT().GetChargePower().Return(4000.0).AnyTimes()
	lp.EXPECT().GetRemainingEnergy().Return(0.0).AnyTimes()
	lp.EXPECT().GetTitle().Return("lp").AnyTimes()
	lp.EXPECT().EffectiveMinPower().Return(1000.0).AnyTimes()
	lp.EXPECT().EffectiveMaxPower().Return(4000.0).AnyTimes()
	lp.EXPECT().GetMode().Return(api.ModeNow).AnyTimes()
	lp.EXPECT().GetAlwaysCharge().Return(api.AlwaysChargeOff).AnyTimes()
	lp.EXPECT().GetStatus().Return(api.StatusC).AnyTimes()
	lp.EXPECT().EffectivePlanTime().Return(time.Time{}).AnyTimes()

	// planner gap padded with the fallback rate in slots 1-2
	rates := api.Rates{{Value: 0.10}, {Value: plannerRateFallback}, {Value: plannerRateFallback}, {Value: 0.10}}

	req, _ := site.loadpointRequest(lp, 4, tariff.SlotDuration, rates)
	assert.Equal(t, []float32{1000, 0, 0, 1000}, req.PDemand)
}
