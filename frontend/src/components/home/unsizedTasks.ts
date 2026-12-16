/**
 * Turns a date picked in an <input type="date"> into the end of that day in local time,
 * so a task scheduled for a day stays "Due" all day instead of turning past due at midnight.
 */
export function endOfLocalDay(value: string): Date | null {
	const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
	if (!match) {
		return null
	}
	const [, year, month, day] = match.map(Number)
	const date = new Date(year!, month! - 1, day!, 23, 59, 0, 0)
	return Number.isNaN(date.getTime()) ? null : date
}
