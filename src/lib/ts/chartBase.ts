import type { Chart, ChartConfiguration, LegendItem } from 'chart.js';

export const PALETTE = {
	card: '#fcfcfc',
	grid: '#e1e1e1',
	text: '#333333',
	faint: '#666666',
	primary: '#0770ef',
	error: '#f53f33',
	errorSoft: '#f45a52',
	success: '#319a84',
	successSoft: '#3cc0a4',
	warning: '#f7b74e'
} as const;

export const GRID = PALETTE.grid;
export const TEXT = PALETTE.text;
export const FAINT = PALETTE.faint;

export const DETECTION = PALETTE.primary;
export const CAPTURE = PALETTE.error;
export const SUCCESS = PALETTE.success;
export const RISK = PALETTE.error;

export const OUTCOME_COLORS = [PALETTE.successSoft, PALETTE.errorSoft, PALETTE.warning];

export const COMPARISON_COLORS = [
	'#0770ef',
	'#7926cb',
	'#ff0881',
	'#319a84',
	'#d38d37',
	'#064491',
	'#a06adb',
	'#1b5249'
];

const PERCENT_CEILING = 100;
const PERCENT_TICKS = [0, 25, 50, 75, 100];

// A line sitting exactly on 0 or 100 is drawn half outside the plot area, so the
// scale runs a little past both ends while the ticks stay on the round numbers.
const PERCENT_HEADROOM = 3;
const UNIT_HEADROOM = 0.03;
const UNIT_TICKS = [0, 0.25, 0.5, 0.75, 1];

// Breathing room between the plot area and the edge of the card, so a line that
// runs to the last point does not touch the frame.
const CONTENT_PADDING = { top: 12, right: 24, bottom: 12, left: 12 };
const RAMP_START_HUE = 220;
const RAMP_END_HUE = 0;

// Past this many lines the legend is worth calling out in the subtitle, since it
// wraps into rows. Every line is still named: on the site a legend entry can be
// clicked to pull one ring out of the group.
export const LEGEND_MAX = 8;
const PERCENT_TICK_STEP = 25;
const VALUE_HEADROOM = '8%';

export const AXIS = {
	trial: 'Trial',
	outcome: 'Outcome',
	defenderCount: 'Number of defenders, n',
	defendersRemaining: 'Defenders remaining',
	defendersRemainingShare: 'Defenders remaining (% of n)',
	evadersFaced: 'Evaders faced (cumulative)',
	elapsed: 'Time since launch (s)',
	shareOfTrials: 'Share of trials (%)',
	shareOfEvaders: 'Share of evaders (%)',
	cumulativeWinRate: 'Cumulative win rate (%)',
	detectionRate: 'Detection rate (%)',
	captureRate: 'Capture rate (%)',
	rate: 'Rate (%)',
	risk: 'Risk (%)',
	circliness: 'Circliness (0–1)'
} as const;

const AXIS_TITLE_FONT = { size: 12, weight: 600 } as const;

export type SweepRow = {
	n: number;
	outcome?: string;
	detection_time?: number;
	capture_time?: number;
	detection_rate?: number;
	capture_rate?: number;
	risk?: number;
};

export type AttritionRow = {
	defenders: number;
	launched: number;
	risk: number;
	capture_rate: number;
};

export type AttritionSeries = {
	n: number;
	points: AttritionRow[];
};

export type ProgressPoint = {
	faced: number;
	capture_rate: number;
	risk: number;
	defenders: number;
	trials: number;
};

export type ProgressSeries = {
	n: number;
	points: ProgressPoint[];
};

export type ComparisonEntry = {
	id: string;
	username: string;
	success_rate: number;
	circliness?: number | null;
	sweep: { n: number; capture_rate: number; risk: number; circliness?: number }[];
};

export function baseOptions(
	title: string,
	yTitle: string,
	xTitle: string,
	subtitle = ''
) {
	return {
		responsive: true,
		maintainAspectRatio: false,
		layout: { padding: CONTENT_PADDING },
		plugins: {
			title: { display: true, text: title, color: TEXT, font: { size: 15 } },
			subtitle: {
				display: subtitle !== '',
				text: subtitle,
				color: FAINT,
				font: { size: 11 },
				padding: { bottom: 10 }
			},
			legend: {
				display: true,
				labels: { color: TEXT, boxWidth: 10, boxHeight: 10, padding: 8, font: { size: 10 } }
			}
		},
		scales: {
			y: {
				title: { display: true, text: yTitle, color: TEXT, font: AXIS_TITLE_FONT },
				ticks: { color: TEXT },
				grid: { color: GRID },
				grace: VALUE_HEADROOM
			},
			x: {
				title: { display: true, text: xTitle, color: TEXT, font: AXIS_TITLE_FONT },
				ticks: { color: TEXT },
				grid: { color: GRID },
				offset: true
			}
		}
	};
}

// A bar chart with one dataset colors each bar on its own, so its legend names
// every bar instead of the single dataset.
export function categoryLegend<T extends ReturnType<typeof baseOptions>>(options: T): T {
	const generateLabels = (chart: Chart): LegendItem[] => {
		const colors = chart.data.datasets[0]?.backgroundColor as string[];
		return (chart.data.labels ?? []).map((label, index) => ({
			text: String(label),
			fillStyle: colors[index],
			strokeStyle: colors[index],
			lineWidth: 0,
			hidden: false,
			index
		}));
	};
	return {
		...options,
		plugins: {
			...options.plugins,
			legend: {
				...options.plugins.legend,
				labels: { ...options.plugins.legend.labels, generateLabels },
				onClick: () => {}
			}
		}
	};
}

export function placementSource(trials: number): string {
	return `Randomized placements · ${trials} ${trials === 1 ? 'trial' : 'trials'}`;
}

export function sweepSource(rows: SweepRow[]): string {
	if (rows.length === 0) return 'Defender count varied';
	const sizes = rows.map((row) => row.n);
	return `Defender count varied · n = ${Math.min(...sizes)}–${Math.max(...sizes)}`;
}

export function percentScale(scale: object) {
	return {
		...scale,
		min: -PERCENT_HEADROOM,
		max: PERCENT_CEILING + PERCENT_HEADROOM,
		ticks: { color: TEXT, stepSize: PERCENT_TICK_STEP },
		afterBuildTicks: (axis: { ticks: { value: number }[] }) => {
			axis.ticks = PERCENT_TICKS.map((value) => ({ value }));
		}
	};
}

export function unitScale(scale: object) {
	return {
		...scale,
		min: -UNIT_HEADROOM,
		max: 1 + UNIT_HEADROOM,
		ticks: { color: TEXT },
		afterBuildTicks: (axis: { ticks: { value: number }[] }) => {
			axis.ticks = UNIT_TICKS.map((value) => ({ value }));
		}
	};
}

// Counts, not percentages: the axis starts at zero, keeps the headroom the
// percent scale has, and never labels a tick with a fraction of a ship.
export function countScale(scale: object) {
	return {
		...scale,
		min: 0,
		grace: VALUE_HEADROOM,
		ticks: { color: TEXT, precision: 0 }
	};
}

export function sweepPoints(rows: SweepRow[]): SweepRow[] {
	return [...rows].sort((a, b) => a.n - b.n);
}

export function rateOf(
	row: SweepRow,
	rateKey: 'detection_rate' | 'capture_rate',
	timeKey: 'detection_time' | 'capture_time'
): number {
	const averaged = row[rateKey];
	if (averaged != null) return averaged;
	const time = row[timeKey];
	return time != null && time >= 0 ? 100 : 0;
}

// Ring size is an ordered quantity, so a chart with one line per n reads as a
// ramp rather than as a set of unrelated colors: the smallest ring is blue and
// the largest is red, and a line's color alone says where it sits in the sweep.
export function seriesRamp(count: number): string[] {
	if (count < 2) return [`hsl(${RAMP_END_HUE}, 70%, 45%)`];
	const span = RAMP_START_HUE - RAMP_END_HUE;
	return Array.from({ length: count }, (_, index) => {
		const hue = RAMP_START_HUE - (span * index) / (count - 1);
		return `hsl(${Math.round(hue)}, 70%, 45%)`;
	});
}

export function riskOf(row: SweepRow): number {
	if (row.risk != null) return row.risk;
	return 100 - rateOf(row, 'capture_rate', 'capture_time');
}

export type { ChartConfiguration };
