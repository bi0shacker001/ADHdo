export type ChoreCondition = 'fresh' | 'soon' | 'due'

/**
 * Describes a repeating chore by how much of its interval has passed since it was last done,
 * the way a condition meter does: no dates, no overdue state.
 */
export function choreCondition(lastDone: Date, repeatAfterSeconds: number, now: Date): ChoreCondition | null {
	if (repeatAfterSeconds <= 0) {
		return null
	}
	const elapsed = (now.getTime() - lastDone.getTime()) / (repeatAfterSeconds * 1000)
	if (elapsed < 0.5) {
		return 'fresh'
	}
	return elapsed < 1 ? 'soon' : 'due'
}
