<template>
	<div>
		<div ref="chartEl" class="price-chart mb-3"></div>
		<LegendList :legends="legends" />
	</div>
</template>

<script lang="ts">
import { defineComponent, type PropType } from "vue";
import {
	axisNameStyle,
	echarts,
	boundaryAxis,
	FONT_FAMILY,
	forecastYAxis,
	hoverDot,
	tooltipStyle,
	tooltipTable,
	lineDefaults,
} from "../Forecast/echarts";
import type { CURRENCY } from "@/types/evcc";
import formatter from "@/mixins/formatter";
import slotChart from "./slotChart";
import colors, { lighterColor, setAlpha } from "@/colors";
import LegendList from "../Sessions/LegendList.vue";
import type { Legend } from "../Sessions/types";
import { slotXAxis, dayBoundarySeries, formatSlotRange, steppedSlots } from "./chart";
import { robustPriceMax, PRICE_SPIKE_CLIP } from "@/utils/robustPriceMax";

interface PriceLine {
	label: string;
	color: string;
	data: (number | null)[]; // null: no price known
}

function dangerColor(): string {
	const style = getComputedStyle(document.documentElement);
	return style.getPropertyValue("--bs-danger").trim() || "#dc3545";
}

function knownPrices(line: PriceLine): number[] {
	return line.data.filter((v) => v !== null);
}

export default defineComponent({
	name: "PriceChart",
	components: { LegendList },
	mixins: [formatter, slotChart],
	props: {
		currency: {
			type: String as PropType<CURRENCY>,
			required: true,
		},
		// fork: request slots without a planner price, filled with a made-up fallback rate
		gridForecastMissing: {
			type: Array as PropType<boolean[]>,
			default: () => [],
		},
	},
	computed: {
		lines(): PriceLine[] {
			const ts = this.evopt.req.time_series;
			const gridImport = this.perKWh(ts.p_N).map((price, i) =>
				this.gridForecastMissing[this.parents[i]!] ? null : price
			);
			return [
				{ label: "Grid Import", color: colors.price || "", data: gridImport },
				{ label: "Grid Export", color: colors.export || "", data: this.perKWh(ts.p_E) },
			];
		},
		// axis ceiling when a real price spikes, same rule as the price forecast
		spikeCap(): number | undefined {
			const prices = this.lines.flatMap(knownPrices);
			const max = robustPriceMax(prices, { threshold: PRICE_SPIKE_CLIP });
			return prices.some((p) => p > max) ? max : undefined;
		},
		chartOption(): Record<string, unknown> {
			return {
				animation: false,
				textStyle: { fontFamily: FONT_FAMILY },
				grid: { top: 28, right: 36, bottom: 34, left: 0, borderWidth: 0 },
				tooltip: {
					trigger: "axis",
					axisPointer: {
						type: "line",
						lineStyle: { color: colors.muted || "", opacity: 0.4 },
					},
					...tooltipStyle(colors.text || ""),
					formatter: this.tooltipFormatter,
				},
				xAxis: [slotXAxis(this.times, this.weekdayShort), boundaryAxis(this.times.length)],
				yAxis: forecastYAxis({
					min: (range: { min: number }) => Math.min(0, range.min),
					// null resets a previous cap, echarts merges options
					max: this.spikeCap ?? null,
					position: "right",
					splitNumber: 3,
					name: this.pricePerKWhUnit(this.currency, true),
					...axisNameStyle(),
					axisLabel: {
						color: colors.muted || "",
						formatter: this.fmtTick,
					},
				}),
				series: [
					dayBoundarySeries(this.times),
					...this.lines.flatMap(this.lineSeries),
					this.spikeMarkers(),
				],
			};
		},
		legends(): Legend[] {
			return this.lines.map((line) => {
				const prices = knownPrices(line);
				return {
					label: line.label,
					color: line.color,
					value: prices.length
						? this.fmtPriceRange(
								Math.min(...prices),
								Math.max(...prices),
								this.currency
							)
						: "",
					type: "line",
				};
			});
		},
	},
	methods: {
		// whole ct, a currency without subunit keeps its decimals
		fmtTick(value: number): string {
			const factor = this.pricePerKWhDisplayFactor(this.currency);
			return this.fmtNumber(value * factor, factor > 1 ? 0 : 2);
		},
		// request prices are per Wh, a split slot keeps its price
		perKWh(prices: number[]): number[] {
			return this.parents.map((p) => (prices[p] ?? 0) * 1000);
		},
		// stepped line with a glow fading out below, like the price forecast
		lineSeries(line: PriceLine) {
			const transparent = setAlpha(line.color, "00") || line.color;
			return [
				{
					type: "line",
					xAxisIndex: 1,
					// a price holds for its whole slot, until the next slot's start
					step: "end",
					data: steppedSlots(line.data),
					symbol: "none",
					silent: true,
					lineStyle: { color: line.color, ...lineDefaults },
					areaStyle: {
						color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
							{ offset: 0, color: lighterColor(line.color) || line.color },
							{ offset: 0.75, color: transparent },
							{ offset: 1, color: transparent },
						]),
					},
				},
				// the stepped line has its points on the slot boundaries. This invisible line
				// carries tooltip and hover dot on the slot's center
				{
					name: line.label,
					type: "line",
					data: line.data,
					...hoverDot(line.color, { opacity: 0 }),
					showSymbol: false,
					lineStyle: { opacity: 0 },
					z: 3,
				},
			];
		},
		// dots at the axis ceiling flag clipped prices, like the price forecast. Always present:
		// echarts merges options and would keep the dots of a removed series
		spikeMarkers() {
			const cap = this.spikeCap;
			const clipped = this.lines.flatMap((line) =>
				line.data.flatMap((v, i) =>
					cap !== undefined && v !== null && v > cap ? [[i, cap]] : []
				)
			);
			return {
				type: "scatter",
				// the boundary axis doesn't trigger the tooltip
				xAxisIndex: 1,
				symbol: "circle",
				symbolSize: 6,
				silent: true,
				z: 5,
				data: clipped,
				itemStyle: { color: dangerColor() },
			};
		},
		tooltipFormatter(
			params: { dataIndex: number; seriesName?: string; value?: number | null }[]
		): string {
			const first = params[0];
			if (!first) return "";
			const rows = params.map((p) => ({
				name: p.seriesName,
				// no price known
				values: [p.value == null ? "-" : this.fmtPricePerKWh(p.value, this.currency)],
			}));
			return tooltipTable(formatSlotRange(this.times, this.dt, first.dataIndex), rows);
		},
	},
});
</script>

<style scoped>
.price-chart {
	height: 178px;
	width: 100%;
}
</style>
