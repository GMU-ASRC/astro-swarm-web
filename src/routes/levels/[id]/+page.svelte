<script lang="ts">
	import { fetchReplay } from '$lib/ts/replayFrames';
	import { whenVisible } from '$lib/ts/visibility';
	import { onMount } from 'svelte';
	import Icon from '@iconify/svelte';
	import AlgorithmView from '$lib/components/AlgorithmView.svelte';
	import { dateTimeLabel } from '$lib/ts/dates';
	import FarpReplay from '$lib/components/FarpReplay.svelte';
	import { genomeStageColor } from '$lib/ts/replayRenderer';
	import ReplayWorkspace from '$lib/components/ReplayWorkspace.svelte';
	import { toneOf, type ReplayGroup } from '$lib/ts/replay';
	import ChartCard from '$lib/components/ChartCard.svelte';
	import WaveHeatmapCard from '$lib/components/WaveHeatmapCard.svelte';
	import {
		isPilot as pilotLevel,
		isSwarm as swarmLevel,
		isSupply as supplyLevel,
		isAssault as assaultLevel,
		hasAttrition as attritionLevel
	} from '$lib/ts/levels';
	import { apiUrl } from '$lib/ts/api';
	import { AXIS } from '$lib/ts/chartBase';
	import { barConfig, lineConfig, headlineRatesConfig, detectionRateConfig, captureRateConfig, combinedRatesConfig, timesConfig } from '$lib/ts/charts';
	import {
		riskConfig,
		trialRiskConfig,
		attritionRiskConfig,
		sweepAttritionConfig,
	} from '$lib/ts/levelCharts';
	import { swarmOutcomeLabel, supplyOutcomeLabel, supplyPlanetCount, type PlayerEvaluation, type Replay } from '$lib/ts/evaluation';
	import { EVADER_CONFIG, PILOT_EVADER_CONFIG, LEADER_CONFIG, assaultEvaderConfig, configRows, defenderConfig } from '$lib/ts/shipConfig';
	import { FARP_LEVELS, levelById } from '$lib/ts/levels';

	interface PageData {
		evaluation: PlayerEvaluation;
	}

	let { data }: { data: PageData } = $props();

	// svelte-ignore state_referenced_locally
	let ev: PlayerEvaluation = $state(data.evaluation);
	let genomeStages = $derived(ev.genome_schedule ?? []);

	let level = $derived(levelById(ev.level_id) ?? FARP_LEVELS[0]);
	let dateLabel = $derived(dateTimeLabel(ev.created_at));
	let pending = $derived(ev.status === 'queued' || ev.status === 'running');
	let percent = $derived(Math.round((ev.progress ?? 0) * 100));

	let outcomes = $derived(ev.results?.outcomes ?? []);
	let successRate = $derived(ev.results?.success_rate ?? 0);
	let levelNumber = $derived(ev.level_number ?? 1);
	let isSwarm = $derived(swarmLevel(levelNumber));
	let isSupply = $derived(supplyLevel(levelNumber));
	let isPilot = $derived(pilotLevel(levelNumber));
	let isAssault = $derived(assaultLevel(levelNumber));
	let hasAttrition = $derived(attritionLevel(levelNumber));
	let attrition = $derived(ev.results?.attrition ?? []);
	let replayTrials = $derived(ev.results?.replay_trials ?? 0);
	let trialDestroyed = $derived(ev.results?.trial_destroyed ?? []);
	let trialResolved = $derived(ev.results?.trial_resolved ?? []);
	let trialsHeldRate = $derived(ev.results?.trials_held_rate ?? successRate);
	let sweepAttrition = $derived(ev.results?.sweep_attrition ?? []);
	let sweepProgress = $derived(ev.results?.sweep_progress ?? []);

	let counts = $derived.by(() => {
		const tally = { win: 0, lose: 0, timeout: 0 };
		for (const outcome of outcomes) {
			if (outcome === 'win') tally.win++;
			else if (outcome === 'lose') tally.lose++;
			else tally.timeout++;
		}
		return tally;
	});

	let detectionTimes = $derived(ev.results?.detection_times ?? []);
	let captureTimes = $derived(ev.results?.capture_times ?? []);
	let goalTimes = $derived(ev.results?.goal_times ?? []);
	let detectionRate = $derived(ev.results?.detection_rate ?? rateOf(detectionTimes));
	let captureRate = $derived(ev.results?.capture_rate ?? rateOf(captureTimes));
	let meanGoalTime = $derived(mean(goalTimes));

	let defenderSettings = $derived(defenderConfig(ev.algorithm));
	let defenderRows = $derived(configRows(defenderSettings));
	let evaderSettings = $derived.by(() => {
		if (isSwarm) return LEADER_CONFIG;
		if (isPilot && !isSupply) return PILOT_EVADER_CONFIG;
		if (isAssault) return assaultEvaderConfig(defenderSettings, levelNumber);
		return EVADER_CONFIG;
	});
	let evaderRows = $derived(configRows(evaderSettings));
	let pilotOutcome = $derived(outcomes[0] ?? 'timeout');
	let pilotDetect = $derived(detectionTimes[0] ?? -1);
	let pilotCapture = $derived(captureTimes[0] ?? -1);
	let pilotGoal = $derived(goalTimes[0] ?? -1);

	function rateOf(times: number[]): number {
		if (times.length === 0) return 0;
		const hits = times.filter((time) => time >= 0).length;
		return Math.round((1000 * hits) / times.length) / 10;
	}

	function mean(times: number[]): number | null {
		const hits = times.filter((time) => time >= 0);
		if (hits.length === 0) return null;
		return Math.round((10 * hits.reduce((a, b) => a + b, 0)) / hits.length) / 10;
	}

	let selectedTrial: number | null = $state(null);
	let selectedReplay: Replay | null = $state(null);
	let loadedReplays = false;

	let sweepRuns = $state<{ n: number; outcome: string; detection_time?: number; capture_time?: number; detection_rate?: number; capture_rate?: number; trial_count?: number; recorded?: boolean }[]>([]);
	let sweepTrials = $state<{ trial: number; outcome: string; recorded?: boolean }[]>([]);
	let selectedN: number | null = $state(null);
	let selectedSweepTrial: number | null = $state(null);
	let selectedSweepReplay: Replay | null = $state(null);
	let loadedSweep = false;

	let stats = $derived.by(() => ev.results?.stats ?? selectedReplay?.stats ?? {});
	let supplyHeld = $derived(pilotOutcome === 'win');
	let supplyPlanets = $derived(supplyPlanetCount(stats));

	let placementGroups = $derived<ReplayGroup[]>([
		{
			label: 'Trials',
			cells: outcomes.map((outcome, index) => {
				const recorded = !isAssault || index < replayTrials;
				return {
					id: index,
					label: index + 1,
					tone: toneOf(outcome),
					title: `Trial ${index + 1}: ${outcome}${recorded ? '' : ' · no recording'}`,
					selected: selectedTrial === index,
					replayable: recorded,
					select: () => loadReplay(index)
				};
			})
		}
	]);

	let placementEmpty = $derived(
		selectedTrial != null && selectedReplay == null
			? 'That trial was simulated but not recorded, so there is nothing to replay.'
			: 'Pick a run to replay it.'
	);

	let sweepEmpty = $derived(
		selectedN != null && selectedSweepReplay == null
			? 'That run was simulated but not recorded, so there is nothing to replay.'
			: 'Pick a ring size to replay it.'
	);

	let placementMeta = $derived.by(() => {
		const replay = selectedReplay;
		if (replay == null) return '';
		return `Trial ${(selectedTrial ?? 0) + 1} · ${replay.outcome} · detected ${fmtTime(replay.detection_time)} · captured ${fmtTime(replay.capture_time)} · reached planet ${fmtTime(replay.goal_time)}`;
	});

	let sweepGroups = $derived<ReplayGroup[]>([
		{
			label: AXIS.defenderCount,
			cells: sweepRuns.map((run) => ({
				id: `n${run.n}`,
				label: run.n,
				tone: sweepTone(run),
				title: `n=${run.n}: ${sweepLabel(run)}${run.recorded === false ? ' · no recording' : ''}`,
				selected: selectedN === run.n,
				replayable: run.recorded !== false,
				select: () => loadSweepReplay(run.n)
			}))
		},
		{
			label: selectedN != null ? `Trials for n = ${selectedN}` : 'Trials',
			cells: sweepTrials.map((trial) => ({
				id: `t${trial.trial}`,
				label: trial.trial + 1,
				tone: toneOf(trial.outcome),
				title: `n=${selectedN} trial ${trial.trial + 1}: ${trial.outcome}${trial.recorded === false ? ' · no recording' : ''}`,
				selected: selectedSweepTrial === trial.trial,
				replayable: trial.recorded !== false,
				select: () => loadSweepTrialReplay(selectedN as number, trial.trial)
			}))
		}
	]);

	let sweepMeta = $derived.by(() => {
		const replay = selectedSweepReplay;
		if (replay == null) return '';
		const trial = selectedSweepTrial !== null ? ` · trial ${selectedSweepTrial + 1}` : '';
		return `n = ${selectedN} defenders${trial} · ${replay.outcome} · detected ${fmtTime(replay.detection_time)} · captured ${fmtTime(replay.capture_time)} · reached planet ${fmtTime(replay.goal_time)}`;
	});

	function sweepTone(run: { outcome: string; capture_rate?: number }): 'win' | 'loss' | 'timeout' {
		// Color an n by how its trials went overall, not by the one trial kept
		// for replay.
		if (run.capture_rate != null) return run.capture_rate > 50 ? 'win' : 'loss';
		return toneOf(run.outcome);
	}

	function sweepLabel(run: { outcome: string; capture_rate?: number }): string {
		if (run.capture_rate != null) return `${run.capture_rate}Trials (%) captured`;
		return run.outcome;
	}

	function fmtTime(time: number | undefined): string {
		return time != null && time >= 0 ? `${time.toFixed(2)}s` : '—';
	}

	function fmtNumber(value: number | undefined, digits = 3): string {
		return value != null && value >= 0 ? value.toFixed(digits) : '—';
	}

	// A replay the worker never recorded comes back with no frames, which would
	// leave the last run on screen or an empty stage with nothing to explain it.
	function playable(replay: Replay | null): boolean {
		return replay != null && (replay.frames?.length ?? 0) > 0;
	}

	async function loadReplay(trial: number) {
		selectedTrial = trial;
		try {
			const replay = await fetchReplay<Replay>(`/api/evaluations/${ev.id}/replay/${trial}`);
			selectedReplay = playable(replay) ? replay : null;
		} catch (err) {
			console.error('Error loading replay:', err);
			selectedReplay = null;
		}
	}

	$effect(() => {
		if (ev.status === 'done' && outcomes.length > 0 && !loadedReplays) {
			loadedReplays = true;
			loadReplay(0);
		}
	});

	async function loadSweepIndex() {
		try {
			const res = await fetch(apiUrl(`/api/evaluations/${ev.id}/sweep-replays`));
			if (!res.ok) return;
			sweepRuns = await res.json();
			if (sweepRuns.length > 0) loadSweepReplay(sweepRuns[0].n);
		} catch (err) {
			console.error('Error loading sweep index:', err);
		}
	}

	async function loadSweepReplay(n: number) {
		selectedN = n;
		selectedSweepTrial = null;
		sweepTrials = [];
		try {
			const replay = await fetchReplay<Replay>(`/api/evaluations/${ev.id}/sweep-replay/${n}`);
			selectedSweepReplay = playable(replay) ? replay : null;
		} catch (err) {
			console.error('Error loading sweep replay:', err);
			selectedSweepReplay = null;
		}
		loadSweepTrialIndex(n);
	}

	async function loadSweepTrialIndex(n: number) {
		if (!sweepRuns.find((run) => run.n === n)?.trial_count) return;
		try {
			const res = await fetch(apiUrl(`/api/evaluations/${ev.id}/sweep-replay/${n}/trials`));
			if (!res.ok) return;
			sweepTrials = await res.json();
		} catch (err) {
			console.error('Error loading sweep trial index:', err);
		}
	}

	async function loadSweepTrialReplay(n: number, trial: number) {
		selectedSweepTrial = trial;
		try {
			const replay = await fetchReplay<Replay>(`/api/evaluations/${ev.id}/sweep-replay/${n}/trial/${trial}`);
			selectedSweepReplay = playable(replay) ? replay : null;
		} catch (err) {
			console.error('Error loading sweep trial replay:', err);
			selectedSweepReplay = null;
		}
	}

	$effect(() => {
		if (ev.status === 'done' && !loadedSweep) {
			loadedSweep = true;
			loadSweepIndex();
		}
	});

	onMount(() => {
		if (!pending) return;
		const interval = setInterval(whenVisible(async () => {
			try {
				const res = await fetch(apiUrl(`/api/evaluations/${ev.id}`));
				if (!res.ok) return;
				const next: PlayerEvaluation = await res.json();
				ev = next;
				if (next.status === 'done' || next.status === 'failed') {
					clearInterval(interval);
				}
			} catch (err) {
				console.error('Error polling evaluation:', err);
			}
		}), 2000);
		return () => clearInterval(interval);
	});
</script>

<svelte:head>
	<title>{ev.username} — AstroSwarm</title>
	<meta name="description" content={`FARP defender benchmark for ${ev.username}.`} />
</svelte:head>

<div class="page">
	<div class="shell page-head">
		<a href={`/gamemodes/levels/${level.slug}`} class="back-link">
			<Icon icon="ph:arrow-left-bold" width="14" />
			{level.name} · {level.subtitle}
		</a>
		<h1 class="page-title name-heading">{ev.username}</h1>
		<p class="page-lede">
			{(ev.level_id ?? 'farp').toUpperCase()} · {ev.defender_count ?? ev.placements?.length ?? 0}
			{isSwarm ? 'agents' : 'defenders'}
			{#if !isPilot}· {ev.trials} trials{/if}
			· {ev.game_version ?? 'v0.0.4'} · submitted {dateLabel}
		</p>
	</div>

	<div class="shell detail">
		{#if ev.status === 'failed'}
			<div class="notice notice-error">
				Evaluation failed{ev.error ? `: ${ev.error}` : '.'}
			</div>
		{:else}
			{#if pending}
				<div class="card progress-card">
					<p class="progress-text">
						Benchmark running — showing partial results. Full data appears when the headless run
						finishes.
					</p>
					<div class="progress-track">
						<div class="progress-fill" style={`width: ${percent}%`}></div>
					</div>
					<p class="progress-percent">{percent}%</p>
				</div>
			{/if}

			{#if outcomes.length > 0}
				{#if isSupply}
					<div class="headline">
						<div class="headline-value" class:won={supplyHeld} class:lost={!supplyHeld}>
							{supplyOutcomeLabel(pilotOutcome, stats)}
						</div>
						<div class="headline-label">
							{ev.results?.evaders_destroyed ?? 0} of {ev.results?.evaders_resolved ?? 0} evaders stopped across {supplyPlanets > 2 ? `all ${supplyPlanets} planets` : 'the pair'}
						</div>
					</div>

					<div class="stat-grid">
						<div class="stat">
							<div class="stat-value">{stats.defenders_total ?? 10}</div>
							<div class="stat-label">Defenders fielded</div>
						</div>
						<div class="stat">
							<div class="stat-value">{stats.defenders_a ?? 0}</div>
							<div class="stat-label">Defenders left on planet A</div>
						</div>
						<div class="stat">
							<div class="stat-value">{stats.defenders_b ?? 0}</div>
							<div class="stat-label">Defenders moved to planet B</div>
						</div>
						{#if supplyPlanets > 2}
							<div class="stat">
								<div class="stat-value">{stats.defenders_c ?? 0}</div>
								<div class="stat-label">Defenders moved to planet C</div>
							</div>
						{/if}
						<div class="stat">
							<div class="stat-value">{(stats.lost_a ?? 0) + (stats.lost_b ?? 0) + (stats.lost_c ?? 0)}</div>
							<div class="stat-label">Defenders lost in captures</div>
						</div>
						<div class="stat">
							<div class="stat-value">{stats.breached_a ?? 0}</div>
							<div class="stat-label">Evaders through on planet A</div>
						</div>
						<div class="stat">
							<div class="stat-value">{stats.breached_b ?? 0}</div>
							<div class="stat-label">Evaders through on planet B</div>
						</div>
						{#if supplyPlanets > 2}
							<div class="stat">
								<div class="stat-value">{stats.breached_c ?? 0}</div>
								<div class="stat-label">Evaders through on planet C</div>
							</div>
						{/if}
						<div class="stat">
							<div class="stat-value">{ev.results?.crossings ?? stats.trips ?? 0}</div>
							<div class="stat-label">Jump gate crossings flown</div>
						</div>
						<div class="stat">
							<div class="stat-value">{successRate}%</div>
							<div class="stat-label">Share of evaders stopped</div>
						</div>
					</div>
				{:else if isSwarm}
					<div class="headline">
						<div class="headline-value" class:won={pilotOutcome === 'win'} class:lost={pilotOutcome !== 'win'}>
							{swarmOutcomeLabel(pilotOutcome, stats)}
						</div>
						<div class="headline-label">Piloted swarm run</div>
					</div>

					<div class="stat-grid">
						<div class="stat">
							<div class="stat-value">{fmtTime(stats.merge_time)}</div>
							<div class="stat-label">Merged</div>
						</div>
						<div class="stat">
							<div class="stat-value">{fmtTime(stats.deliver_time)}</div>
							<div class="stat-label">Delivered</div>
						</div>
						<div class="stat">
							<div class="stat-value">{fmtTime(stats.escape_time)}</div>
							<div class="stat-label">Escaped</div>
						</div>
						<div class="stat">
							<div class="stat-value">{fmtNumber(stats.minimum_loss)}</div>
							<div class="stat-label">Minimum loss</div>
						</div>
						<div class="stat">
							<div class="stat-value">{fmtNumber(stats.circliness)}</div>
							<div class="stat-label">Circliness at the end</div>
						</div>
						<div class="stat">
							<div class="stat-value">{stats.agents ?? ev.defender_count ?? 0}</div>
							<div class="stat-label">Agents herded across {stats.groups ?? 2} groups</div>
						</div>
					</div>
				{:else if isPilot}
					<div class="headline">
						<div class="headline-value" class:won={pilotOutcome === 'win'} class:lost={pilotOutcome !== 'win'}>
							{pilotOutcome === 'win' ? 'Planet reached' : pilotOutcome === 'lose' ? 'Caught' : 'Out of time'}
						</div>
						<div class="headline-label">Piloted run</div>
					</div>

					<div class="stat-grid">
						<div class="stat">
							<div class="stat-value">{fmtTime(pilotDetect)}</div>
							<div class="stat-label">Detected</div>
						</div>
						<div class="stat">
							<div class="stat-value">{fmtTime(pilotCapture)}</div>
							<div class="stat-label">Captured</div>
						</div>
						<div class="stat">
							<div class="stat-value">{fmtTime(pilotGoal)}</div>
							<div class="stat-label">Reached planet</div>
						</div>
						<div class="stat">
							<div class="stat-value">{ev.defender_count ?? ev.placements?.length ?? 0}</div>
							<div class="stat-label">Defenders faced</div>
						</div>
					</div>
				{:else}
					<div class="headline">
						<div class="headline-value won">{successRate}%</div>
						<div class="headline-label">{isAssault ? 'Capture success rate' : 'Success rate'}</div>
						<div class="headline-breakdown">
							<span class="tally-win">{counts.win} {isAssault ? 'held' : 'captured'}</span>
							<span class="tally-loss">{counts.lose} {isAssault ? 'breached' : 'reached the planet'}</span>
							{#if counts.timeout > 0}
								<span class="tally-warn">{counts.timeout} timeouts</span>
							{/if}
						</div>
					</div>

					{#if isAssault}
						<div class="stat-grid">
							<div class="stat">
								<div class="stat-value">{ev.results?.risk ?? Math.round((100 - successRate) * 10) / 10}%</div>
								<div class="stat-label">Risk</div>
							</div>
							<div class="stat">
								<div class="stat-value">{ev.results?.evaders_destroyed ?? 0} / {ev.results?.evaders_resolved ?? 0}</div>
								<div class="stat-label">Evaders {levelNumber === 1 ? 'spotted' : 'destroyed'}</div>
							</div>
							<div class="stat">
								<div class="stat-value">{ev.results?.breaches ?? 0}</div>
								<div class="stat-label">Evaders that reached the planet</div>
							</div>
							{#if hasAttrition}
								<div class="stat">
									<div class="stat-value">{ev.results?.defenders_lost ?? 0}</div>
									<div class="stat-label">Defenders lost</div>
								</div>
							{/if}
							<div class="stat">
								<div class="stat-value">{ev.results?.trials_held_rate ?? 0}%</div>
								<div class="stat-label">Trials held</div>
							</div>
							{#if ev.results?.circliness != null}
								<div class="stat">
									<div class="stat-value">{ev.results.circliness.toFixed(3)}</div>
									<div class="stat-label">Average circliness</div>
								</div>
							{/if}
							<div class="stat">
								<div class="stat-value">{ev.defender_count ?? ev.placements?.length ?? 0}</div>
								<div class="stat-label">Defenders placed</div>
							</div>
						</div>
					{:else}
						<div class="stat-grid">
							<div class="stat">
								<div class="stat-value">{detectionRate}%</div>
								<div class="stat-label">Detection rate</div>
							</div>
							<div class="stat">
								<div class="stat-value">{captureRate}%</div>
								<div class="stat-label">Capture rate</div>
							</div>
							<div class="stat">
								<div class="stat-value">{meanGoalTime != null ? `${meanGoalTime}s` : '—'}</div>
								<div class="stat-label">Mean time for the evader to reach the planet</div>
							</div>
							<div class="stat">
								<div class="stat-value">{ev.defender_count ?? ev.placements?.length ?? 0}</div>
								<div class="stat-label">Defenders placed</div>
							</div>
						</div>
					{/if}
				{/if}

				<div class="config-grid">
					<div class="card config">
						<h2 class="config-title">{isSwarm ? 'Swarm agent config' : 'Defender config'}</h2>
						<dl class="config-rows">
							{#each defenderRows as row}
								<dt>{row.label}</dt>
								<dd>{row.value}</dd>
							{/each}
						</dl>
					</div>
					<div class="card config">
						<h2 class="config-title config-title-enemy">{isSwarm ? 'Leader config' : 'Evader config'}</h2>
						<dl class="config-rows">
							{#each evaderRows as row}
								<dt>{row.label}</dt>
								<dd>{row.value}</dd>
							{/each}
						</dl>
						<p class="config-note">
							{isSwarm
								? 'The leader is flown by the player. The agents cannot tell it apart from one of their own, which is what lets it steer the mill.'
								: isSupply
									? 'Five evaders per planet drive straight at it from the arena edges. The player flies an unarmed shuttle that reads to the defenders as an ally, so it steers the line through their own algorithm rather than fighting.'
									: isPilot
										? 'The evader is flown by the player from a chosen point on the outer ring.'
										: levelNumber === 5
											? 'Waves of five evaders drive straight at the planet from the arena edges.'
											: 'The evader drives straight at the planet from a random point on the outer ring.'}
						</p>
					</div>
				</div>

				{#if !isPilot}
					<div class="chart-grid">
						<ChartCard
							config={headlineRatesConfig(
								detectionRate,
								captureRate,
								isAssault ? trialsHeldRate : successRate,
								outcomes.length,
								isAssault
							)}
						/>
						{#if !isAssault}
							<ChartCard config={lineConfig(outcomes)} downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/line.png`)} />
						{/if}
						<ChartCard config={barConfig(outcomes)} downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/bar.png`)} />
						{#if isAssault && trialResolved.length > 0}
							<ChartCard
								config={trialRiskConfig(trialDestroyed, trialResolved)}
								downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/trial-risk.png`)}
							/>
						{/if}
						{#if sweepRuns.length > 0}
							<ChartCard config={detectionRateConfig(sweepRuns)} downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/sweep.png`)} />
							<ChartCard config={captureRateConfig(sweepRuns)} downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/capture.png`)} />
							<ChartCard config={combinedRatesConfig(sweepRuns)} />
							<ChartCard config={riskConfig(sweepRuns)} downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/risk.png`)} />
						{/if}
						{#if attrition.length > 1}
							<ChartCard config={attritionRiskConfig(attrition)} downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/attrition.png`)} />
						{/if}
						{#if sweepProgress.length > 0}
							<WaveHeatmapCard series={sweepProgress} key="capture_rate" title="Capture Rate vs. Evaders Faced" downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/ring-capture.png`)} />
							<WaveHeatmapCard series={sweepProgress} key="risk" title="Risk vs. Evaders Faced" downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/ring-risk.png`)} />
							{#if hasAttrition}
								<WaveHeatmapCard series={sweepProgress} key="defenders" title="Defenders Remaining vs. Evaders Faced" downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/ring-attrition.png`)} />
							{/if}
						{/if}
						{#if sweepAttrition.length > 0}
							<ChartCard config={sweepAttritionConfig(sweepAttrition)} downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/sweep-attrition.png`)} />
						{/if}
						{#if detectionTimes.length > 0}
							<ChartCard config={timesConfig(detectionTimes, captureTimes)} downloadUrl={apiUrl(`/api/evaluations/${ev.id}/chart/times.png`)} />
						{/if}
					</div>

					<section class="block">
						<h2 class="section-title">Runs ({outcomes.length})</h2>
						<p class="block-note">
							{#if isAssault}
								Each cell is one trial: a stream of evaders against the submitted scatter, run
								until the line is spent or the clock stops. Green held, red let one through.
								{#if replayTrials > 0 && replayTrials < outcomes.length}
									Only the first {replayTrials} keep a recording; the rest are counted but cannot be
									replayed.
								{/if}
							{:else}
								Each cell is one trial — green intercepted, red reached the planet. Pick a run to
								replay it.
							{/if}
						</p>
						<ReplayWorkspace
							groups={placementGroups}
							replay={selectedReplay}
							meta={placementMeta}
							empty={placementEmpty}
						/>
					</section>
				{:else if selectedReplay}
					<section class="block">
						<h2 class="section-title">Recorded flight</h2>
						<p class="block-note">
							{#if isSupply}
								The assault as the player saw it, rendered from the movement recorded in game. Every
								planet is fought at once, and the recording follows whichever planet the shuttle was on.
							{:else}
								The player's own flight, rendered from the movement recorded in game.
							{/if}
						</p>
						<div class="card replay">
							<div class="replay-meta">
								{#if isSwarm}
									{selectedReplay.outcome} · merged {fmtTime(stats.merge_time)} · delivered
									{fmtTime(stats.deliver_time)} · escaped {fmtTime(stats.escape_time)}
								{:else}
									{selectedReplay.outcome} · detected {fmtTime(selectedReplay.detection_time)} · captured
									{fmtTime(selectedReplay.capture_time)} · reached planet {fmtTime(selectedReplay.goal_time)}
								{/if}
							</div>
							<FarpReplay replay={selectedReplay} mode={isSwarm ? 'swarm' : 'defense'} />
						</div>
					</section>
				{/if}

				{#if sweepRuns.length > 0}
					<section class="block">
						<h2 class="section-title">Ring sweep runs ({sweepRuns.length})</h2>
						<p class="block-note">
							Each ring size is simulated repeatedly — n defenders spread around the target, each
							one dropped at a random angle inside its own slice of the ring and facing a random
							way. A green n means most of its trials captured the evader. Pick an n to replay it.
						</p>
						<ReplayWorkspace
							groups={sweepGroups}
							replay={selectedSweepReplay}
							meta={sweepMeta}
							empty={sweepEmpty}
						/>
					</section>
				{/if}

				{#if genomeStages.length > 1}
					<section class="block">
						<h2 class="section-title">Genome switches</h2>
						<p class="block-note">
							The defenders changed genome {genomeStages.length - 1}
							{genomeStages.length === 2 ? 'time' : 'times'} as the line thinned. In the replays each
							genome flies in its own color, and the benchmark switches at the same share of the line.
						</p>
						{#each genomeStages as stage, index}
							<div class="card algorithm genome-stage">
								<div class="genome-stage-head">
									<span class="genome-swatch" style={`background:${stage.color ? `#${stage.color}` : genomeStageColor(index)}`}></span>
									<strong>{stage.name}</strong>
									<span class="genome-stage-at">
										{index === 0 ? `From launch, n = ${stage.at_defenders}` : `Switched at n = ${stage.at_defenders}`}
									</span>
								</div>
								<AlgorithmView scripts={stage.algorithm} />
							</div>
						{/each}
					</section>
				{:else}
					<section class="block">
						<h2 class="section-title">
							{isSwarm
								? 'Swarm agent algorithm'
								: isPilot && !isSupply
									? 'Opponent algorithm'
									: 'Defender algorithm'}
						</h2>
						<div class="algorithm-board">
							<AlgorithmView scripts={ev.algorithm} />
						</div>
					</section>
				{/if}
			{:else if !pending}
				<div class="notice">No benchmark data available.</div>
			{/if}
		{/if}
	</div>
</div>

<style>
	.name-heading {
		margin-top: 1.25rem;
	}

	.detail {
		padding-bottom: 6rem;
	}

	.progress-card {
		padding: 1.5rem;
		margin-bottom: 2rem;
	}

	.progress-text {
		font-size: 0.9rem;
		color: var(--color-dim);
		text-align: center;
	}

	.progress-track {
		height: 8px;
		margin-top: 1rem;
		background: var(--color-ink);
		border: 1px solid var(--color-line);
		border-radius: 4px;
		overflow: hidden;
	}

	.progress-fill {
		height: 100%;
		background: var(--color-brand);
		transition: width 0.4s;
	}

	.progress-percent {
		margin-top: 0.5rem;
		text-align: center;
		font-size: 0.8rem;
		color: var(--color-faint);
	}

	.headline {
		margin-bottom: 1.25rem;
	}

	.headline-value {
		font-size: clamp(1.8rem, 5vw, 2.6rem);
		font-weight: 600;
		line-height: 1;
	}

	.headline-value.won {
		color: var(--color-win);
	}

	.headline-value.lost {
		color: var(--color-loss);
	}

	.headline-label {
		margin-top: 0.5rem;
		font-size: 0.75rem;
		letter-spacing: 0.14em;
		text-transform: uppercase;
		color: var(--color-faint);
	}

	.headline-breakdown {
		display: flex;
		flex-wrap: wrap;
		gap: 1.25rem;
		margin-top: 0.6rem;
		font-size: 0.85rem;
	}

	.tally-win {
		color: var(--color-win);
	}

	.tally-loss {
		color: var(--color-loss);
	}

	.tally-warn {
		color: var(--color-warn);
	}

	.stat-grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(9rem, 100%), 1fr));
		gap: 0.5rem;
	}

	.stat {
		padding: 0.75rem 0.9rem;
	}

	.stat-value {
		font-size: 1.3rem;
	}

	.stat-label {
		margin-top: 0.25rem;
		font-size: 0.72rem;
		line-height: 1.35;
	}

	.config-grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(18rem, 100%), 1fr));
		gap: 0.5rem;
		margin-top: 1.25rem;
	}

	.config {
		padding: 1rem 1.2rem;
	}

	.config-title {
		font-size: 0.75rem;
		font-weight: 600;
		letter-spacing: 0.14em;
		text-transform: uppercase;
		color: var(--color-brand);
	}

	.config-title-enemy {
		color: var(--color-loss);
	}

	.config-rows {
		display: grid;
		grid-template-columns: 1fr auto;
		gap: 0.3rem 1rem;
		margin-top: 0.7rem;
		font-size: 0.85rem;
	}

	.config-rows dt {
		color: var(--color-dim);
	}

	.config-rows dd {
		text-align: right;
		color: var(--color-heading);
	}

	.config-note {
		margin-top: 0.7rem;
		font-size: 0.78rem;
		line-height: 1.55;
		color: var(--color-faint);
	}

	.chart-grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(24rem, 100%), 1fr));
		gap: 0.75rem;
		margin-top: 1.5rem;
	}

	.block {
		margin-top: 3rem;
	}

	.block-note {
		margin-top: 0.5rem;
		max-width: 48rem;
		font-size: 0.85rem;
		line-height: 1.6;
		color: var(--color-dim);
	}

	.replay {
		max-width: 54rem;
		margin-top: 1.25rem;
		padding: 1.25rem;
	}

	.replay-meta {
		margin-bottom: 0.85rem;
		font-size: 0.78rem;
		color: var(--color-faint);
	}

	.algorithm-board {
		margin-top: 1.25rem;
	}

	.algorithm {
		margin-top: 1.25rem;
		padding: 1.4rem;
		overflow-x: auto;
	}

	.genome-stage-head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.6rem;
		margin-bottom: 1rem;
		color: var(--color-heading);
	}

	.genome-swatch {
		width: 0.9rem;
		height: 0.9rem;
		flex-shrink: 0;
	}

	.genome-stage-at {
		color: var(--color-faint);
		font-size: 0.8rem;
	}
</style>
