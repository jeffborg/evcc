import PriceChart from "./PriceChart.vue";
import Card from "../Helper/Card.vue";
import type { Meta, StoryFn } from "@storybook/vue3";
import { CURRENCY } from "@/types/evcc";
import { evopt, home, timestamps } from "./stories.fixture";

export default {
  title: "Optimize/PriceChart",
  component: PriceChart,
  parameters: {
    layout: "padded",
  },
} as Meta<typeof PriceChart>;

const Template: StoryFn<typeof PriceChart> = (args) => ({
  components: { PriceChart, Card },
  setup() {
    return { args };
  },
  template: `<div class="container px-0"><Card edge-to-edge class="box-pull-out"><PriceChart v-bind="args" /></Card></div>`,
});

export const Default = Template.bind({});
Default.args = { evopt: evopt([home]), timestamp: timestamps[0], currency: CURRENCY.EUR };

// evening demand window without a planner price, sent to the optimizer as a fallback rate
const missing = timestamps.map((_, i) => i >= 36 && i < 52);
const withGap = evopt([home]);
withGap.req.time_series.p_N = withGap.req.time_series.p_N.map((p, i) => (missing[i] ? 0.02 : p));

export const MissingForecast = Template.bind({});
MissingForecast.args = { ...Default.args, evopt: withGap, gridForecastMissing: missing };

// a real price spike clips at the axis ceiling
const withSpike = evopt([home]);
withSpike.req.time_series.p_N = withSpike.req.time_series.p_N.map((p, i) =>
  i >= 40 && i < 44 ? 0.015 : p
);

export const Spike = Template.bind({});
Spike.args = { ...Default.args, evopt: withSpike };
