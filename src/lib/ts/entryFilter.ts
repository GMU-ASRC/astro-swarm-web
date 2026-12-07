interface FilterableEntry {
	id: string;
	player_id: string;
	success_rate: number | null;
	created_at: string | null;
}

function createdTime(entry: FilterableEntry): number {
	return entry.created_at ? new Date(entry.created_at).getTime() : 0;
}

function isNewer(candidate: FilterableEntry, current: FilterableEntry): boolean {
	return createdTime(candidate) > createdTime(current);
}

function isBetter(candidate: FilterableEntry, current: FilterableEntry): boolean {
	const candidateRate = candidate.success_rate ?? -1;
	const currentRate = current.success_rate ?? -1;
	if (candidateRate !== currentRate) return candidateRate > currentRate;
	return isNewer(candidate, current);
}

export function latestAndBestEntries<Entry extends FilterableEntry>(
	entries: Entry[],
	defenderCountOf: (entry: Entry) => number | null | undefined
): Entry[] {
	const latestByGroup = new Map<string, Entry>();
	const bestByGroup = new Map<string, Entry>();

	for (const entry of entries) {
		const groupKey = `${entry.player_id}:${defenderCountOf(entry) ?? 'none'}`;
		const latest = latestByGroup.get(groupKey);
		if (!latest || isNewer(entry, latest)) latestByGroup.set(groupKey, entry);
		if (entry.success_rate === null || entry.success_rate === undefined) continue;
		const best = bestByGroup.get(groupKey);
		if (!best || isBetter(entry, best)) bestByGroup.set(groupKey, entry);
	}

	const keptIds = new Set<string>();
	for (const entry of latestByGroup.values()) keptIds.add(entry.id);
	for (const entry of bestByGroup.values()) keptIds.add(entry.id);
	return entries.filter((entry) => keptIds.has(entry.id));
}
