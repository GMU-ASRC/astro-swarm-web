import type { ChartConfiguration } from 'chart.js';

import {
	AXIS,
	CAPTURE,
	DETECTION,
	OUTCOME_COLORS,
	SUCCESS,
	baseOptions,
	categoryLegend,
	percentScale,
	placementSource,
	rateOf,
	sweepPoints,
	sweepSource,
	type SweepRow
} from '$lib/ts/chartBase';

const TRIAL_LABELS = ['Evader detected', 'Evader captured', 'Defenders win'];

// An assault trial is a stream of evaders rather than one approach, so its
// detection and capture bars are shares of the evaders sent, not of the trials.
const ASSAULT_LABELS = ['Evaders detected', 'Evaders destroyed', 'Trials with no breach'];

export function headlineRatesConfig(
	detectionRate: number,
	captureRate: number,
	successRate: number,
	trials: number,
	assault = false
): ChartConfiguration {
	const options = categoryLegend(
		baseOptions(
			'Outcome Rates',
			assault ? AXIS.shareOfEvaders : AXIS.shareOfTrials,
			AXIS.outcome,
			placementSource(trials)
		)
	);
	options.scales.y = percentScale(options.scales.y) as never;

	return {
		type: 'bar',
		data: {
			labels: assault ? ASSAULT_LABELS : TRIAL_LABELS,
			datasets: [
				{
					label: assault ? 'Share of evaders' : 'Share of trials',
					data: [detectionRate, captureRate, successRate],
					backgroundColor: [DETECTION, CAPTURE, SUCCESS]
				}
			]
		},
		options
	};
}

export function lineConfig(outcomes: string[]): ChartConfiguration {
	let wins = 0;
	const labels: number[] = [];
	const data: number[] = [];
	outcomes.forEach((outcome, index) => {
		if (outcome === 'win') wins += 1;
		labels.push(index + 1);
		data.push((100 * wins) / (index + 1));
	});

	const options = baseOptions(
		'Cumulative Win Rate',
		AXIS.cumulativeWinRate,
		AXIS.trial,
		placementSource(outcomes.length)
	);
	options.scales.y = percentScale(options.scales.y) as never;

	return {
		type: 'line',
		data: {
			labels,
			datasets: [
				{ label: 'Cumulative win rate', data, borderColor: DETECTION, backgroundColor: DETECTION, pointRadius: 0, borderWidth: 2, tension: 0.1 }
			]
		},
		options
	};
}

export function barConfig(outcomes: string[]): ChartConfiguration {
	const counts = { win: 0, lose: 0, timeout: 0 };
	for (const outcome of outcomes) {
		if (outcome === 'win') counts.win += 1;
		else if (outcome === 'lose') counts.lose += 1;
		else counts.timeout += 1;
	}
	const total = Math.max(1, outcomes.length);
	const values = [
		(100 * counts.win) / total,
		(100 * counts.lose) / total,
		(100 * counts.timeout) / total
	];

	const options = categoryLegend(
		baseOptions(
			'Outcome Breakdown',
			AXIS.shareOfTrials,
			AXIS.outcome,
			placementSource(outcomes.length)
		)
	);
	options.scales.y = percentScale(options.scales.y) as never;

	return {
		type: 'bar',
		data: {
			labels: ['Intercept', 'Planet hit', 'Timeout'],
			datasets: [{ label: 'Share of trials', data: values, backgroundColor: [...OUTCOME_COLORS] }]
		},
		options
	};
}

function sweepRateConfig(
	rows: SweepRow[],
	rateKey: 'detection_rate' | 'capture_rate',
	timeKey: 'detection_time' | 'capture_time',
	title: string,
	yTitle: string,
	color: string
): ChartConfiguration {
	const points = sweepPoints(rows);
	const rate = (row: SweepRow) => rateOf(row, rateKey, timeKey);

	const options = baseOptions(title, yTitle, AXIS.defenderCount, sweepSource(rows));
	options.scales.y = percentScale(options.scales.y) as never;

	return {
		type: 'line',
		data: {
			labels: points.map((point) => point.n),
			datasets: [
				{ label: yTitle, data: points.map(rate), borderColor: color, backgroundColor: color, pointRadius: 0, borderWidth: 2 }
			]
		},
		options
	};
}

export function detectionRateConfig(rows: SweepRow[]): ChartConfiguration {
	return sweepRateConfig(
		rows,
		'detection_rate',
		'detection_time',
		'Detection Rate by Number of Defenders',
		AXIS.detectionRate,
		DETECTION
	);
}

export function captureRateConfig(rows: SweepRow[]): ChartConfiguration {
	return sweepRateConfig(
		rows,
		'capture_rate',
		'capture_time',
		'Capture Rate by Number of Defenders',
		AXIS.captureRate,
		CAPTURE
	);
}

export function combinedRatesConfig(rows: SweepRow[]): ChartConfiguration {
	const points = sweepPoints(rows);
	const options = baseOptions(
		'Detection and Capture Rates by Number of Defenders',
		AXIS.rate,
		AXIS.defenderCount,
		sweepSource(rows)
	);
	options.scales.y = percentScale(options.scales.y) as never;

	return {
		type: 'line',
		data: {
			labels: points.map((point) => point.n),
			datasets: [
				{
					label: 'Detected',
					data: points.map((point) => rateOf(point, 'detection_rate', 'detection_time')),
					borderColor: DETECTION,
					backgroundColor: DETECTION,
					pointRadius: 0,
					borderWidth: 2
				},
				{
					label: 'Captured',
					data: points.map((point) => rateOf(point, 'capture_rate', 'capture_time')),
					borderColor: CAPTURE,
					backgroundColor: CAPTURE,
					pointRadius: 0,
					borderWidth: 2
				}
			]
		},
		options
	};
}

export function timesConfig(detection: number[], capture: number[]): ChartConfiguration {
	const count = Math.max(detection.length, capture.length);
	const labels = Array.from({ length: count }, (_, index) => index + 1);
	const clamp = (values: number[]) =>
		labels.map((_, index) => {
			const value = values[index];
			return value != null && value >= 0 ? value : 0;
		});

	return {
		type: 'bar',
		data: {
			labels,
			datasets: [
				{ label: 'Detection', data: clamp(detection), backgroundColor: DETECTION },
				{ label: 'Capture', data: clamp(capture), backgroundColor: CAPTURE }
			]
		},
		options: baseOptions(
			'Detection and Capture Times',
			AXIS.elapsed,
			AXIS.trial,
			placementSource(count)
		)
	};
}
