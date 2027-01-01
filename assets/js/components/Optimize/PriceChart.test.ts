import { shallowMount, config } from "@vue/test-utils";
import { describe, expect, test, vi } from "vite-plus/test";
import PriceChart from "./PriceChart.vue";
import { CURRENCY } from "@/types/evcc";

// options only, no rendering
vi.mock("@/mixins/echartsChart", () => ({ default: {} }));

config.global.mocks["$i18n"] = { locale: "en" };

const QUARTER = 900;

function chart(p_N: number[], gridForecastMissing?: boolean[], dt = p_N.map(() => QUARTER)) {
  const evopt = { req: { time_series: { dt, p_N, p_E: p_N.map(() => 0.0001) } } };
  const wrapper = shallowMount(PriceChart, {
    props: {
      evopt,
      gridForecastMissing,
      timestamp: "2027-01-01T00:00:00Z",
      currency: CURRENCY.AUD,
    } as any,
  });
  const vm = wrapper.vm as any;
  const { series, yAxis } = vm.chartOption;
  return {
    step: series[1].data,
    hover: series[2].data,
    dots: series.at(-1).data,
    max: yAxis.max,
    legend: vm.legends[0].value,
  };
}

describe("optimize price chart", () => {
  // regression: an upstream rewrite of the chart dropped this once
  test("leaves a gap for fallback prices", () => {
    const { step, hover, dots, max, legend } = chart(
      [0.00025, 0.02, 0.02, 0.0005],
      [false, true, true, false]
    );
    expect(hover).toEqual([0.25, null, null, 0.5]);
    // the slot before the gap is drawn up to its end
    expect(step).toEqual([
      [-0.5, 0.25],
      [0.5, 0.25],
      [0.5, null],
      [1.5, null],
      [2.5, 0.5],
      [3.5, 0.5],
    ]);
    expect(max).toBe(null);
    expect(dots).toEqual([]);
    expect(legend).not.toContain("2,000");
  });

  test("a flagged clock hour covers all of its quarters", () => {
    const { hover } = chart([0.00025, 0.005], [false, true], [QUARTER, 4 * QUARTER]);
    expect(hover).toEqual([0.25, null, null, null, null]);
  });

  test("clips a real spike and marks it", () => {
    const { hover, dots, max } = chart([0.00025, 0.015, 0.0005], [false, false, false]);
    expect(hover).toEqual([0.25, 15, 0.5]);
    expect(max).toBe(3);
    expect(dots).toEqual([[1, 3]]);
  });

  test("copes without any known price", () => {
    const { hover, legend } = chart([0.02, 0.02], [true, true]);
    expect(hover).toEqual([null, null]);
    expect(legend).toBe("");
  });
});
