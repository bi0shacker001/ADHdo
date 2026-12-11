import {formatDate} from '@/helpers/time/formatDate'

/**
 * Neutral wording for a fixed-day deadline: "Due Dec 12" or "Was due Dec 9".
 * Past deadlines are stated as a fact, never as a warning.
 */
export function deadlineText(
	t: (key: string, values: Record<string, unknown>) => string,
	deadline: string | Date,
	now: Date = new Date(),
): string {
	const due = deadline instanceof Date ? deadline : new Date(deadline)
	const date = formatDate(due, 'MMM D')
	return due.getTime() < now.getTime()
		? t('task.plan.wasDue', {date})
		: t('task.plan.deadline', {date})
}
