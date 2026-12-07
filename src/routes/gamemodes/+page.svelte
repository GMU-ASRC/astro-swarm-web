<script lang="ts">
	import Icon from '@iconify/svelte';
	import Spaceship from '$lib/components/Spaceship.svelte';
	import type { ShipVariant } from '$lib/ts/ships';

	const modes: {
		href: string;
		variant: ShipVariant;
		name: string;
		tagline: string;
		blurb: string;
		facts: string[];
	}[] = [
		{
			href: '/gamemodes/levels',
			variant: 'blue',
			name: 'Levels',
			tagline: 'Single player · eight levels',
			blurb:
				'Place or scatter defenders around the planet and program how they hunt. Submissions are replayed on dedicated workers and scored on how many evaders are spotted and caught, and on how well the defenders circle.',
			facts: ['8 levels', 'Headless benchmarks', 'Replays and charts']
		},
		{
			href: '/gamemodes/survive',
			variant: 'green',
			name: 'Survive',
			tagline: 'Two players · two minutes',
			blurb:
				'Two commanders herd wandering ships into planetary defenses while waves of evaders close in on both bases. Whoever lets fewest evaders through wins the match.',
			facts: ['Head to head', 'Match reports', 'APM telemetry']
		},
		{
			href: '/gamemodes/simulator',
			variant: 'purple',
			name: 'Simulator',
			tagline: 'Sandbox · separate from the game',
			blurb:
				'Design species, program them with blocks, and let the swarm loose in an arena of walls, obstacles and spawn zones. Uploaded runs keep the full recording and the logic behind every species.',
			facts: ['Custom species', 'Replays', 'Species logic']
		}
	];
</script>

<svelte:head>
	<title>Game Modes — AstroSwarm</title>
	<meta name="description" content="Browse AstroSwarm game modes and the data behind every recorded run." />
</svelte:head>

<div class="page">
	<div class="shell page-head">
		<h1 class="page-title">Pick a mode</h1>
		<p class="page-lede">
			Every mode records what happened in game and publishes it here. Choose a mode to browse its
			levels, entries, and match reports.
		</p>
	</div>

	<div class="shell modes">
		{#each modes as mode}
			<a href={mode.href} class="card-link mode">
				<div class="mode-art">
					<Spaceship variant={mode.variant} size="56" />
				</div>

				<div class="mode-body">
					<h2 class="mode-name">{mode.name}</h2>
					<p class="mode-tagline">{mode.tagline}</p>
					<p class="mode-blurb">{mode.blurb}</p>

					<div class="mode-foot">
						<div class="mode-facts">
							{#each mode.facts as fact}
								<span class="badge">{fact}</span>
							{/each}
						</div>

						<span class="mode-cta">
							Open mode
							<Icon icon="ph:arrow-right-bold" width="14" />
						</span>
					</div>
				</div>
			</a>
		{/each}
	</div>
</div>

<style>
	.modes {
		display: flex;
		flex-direction: column;
		gap: 0.6rem;
		padding-bottom: 4rem;
	}

	.mode {
		display: flex;
		align-items: flex-start;
		gap: 1.25rem;
		padding: 1.1rem 1.4rem;
	}

	.mode-art {
		flex-shrink: 0;
	}

	.mode-body {
		flex: 1;
		min-width: 0;
	}

	.mode-name {
		font-size: 1.15rem;
		font-weight: 600;
	}

	.mode-tagline {
		margin-top: 0.15rem;
		font-size: 0.72rem;
		letter-spacing: 0.12em;
		text-transform: uppercase;
		color: var(--color-faint);
	}

	.mode-blurb {
		margin-top: 0.5rem;
		font-size: 0.85rem;
		line-height: 1.5;
		color: var(--color-dim);
	}

	.mode-foot {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.75rem;
		margin-top: 0.75rem;
	}

	.mode-facts {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}

	.mode-cta {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		font-size: 0.85rem;
		font-weight: 500;
		color: var(--color-brand-hover);
	}

	@media (max-width: 640px) {
		.mode {
			flex-direction: column;
			gap: 0.75rem;
			padding: 1rem;
		}
	}
</style>
