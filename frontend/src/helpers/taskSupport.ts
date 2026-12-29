// These are optional self-reported task preferences, not medical observations.
// They never change the canonical task, plan, deadlines, budget or reminders.
export type TaskEase = 'unanswered' | 'easier' | 'harder'
export type TaskPresentation = 'next' | 'checklist'

export interface TaskSupportProfile {
	version: 1
	starting: TaskEase
	organizing: TaskEase
	estimating: TaskEase
	presentation: TaskPresentation
	show_effort: boolean
}

function ease(value: unknown): TaskEase {
	return value === 'easier' || value === 'harder' ? value : 'unanswered'
}

export function normalizeTaskSupport(input: unknown): TaskSupportProfile {
	const value = input && typeof input === 'object' && !Array.isArray(input)
		? input as Record<string, unknown> : {}
	const profile = value.version === 1 ? value : {}
	return {
		version: 1,
		starting: ease(profile.starting),
		organizing: ease(profile.organizing),
		estimating: ease(profile.estimating),
		presentation: profile.presentation === 'checklist' ? 'checklist' : 'next',
		show_effort: profile.show_effort !== false,
	}
}

// Keep choices the user edited, while incorporating the latest account data
// for fields they left untouched. A refresh is never itself a settings write.
export function rebaseTaskSupportDraft(
	previous: TaskSupportProfile,
	draft: TaskSupportProfile,
	refreshed: TaskSupportProfile,
): TaskSupportProfile {
	function keepEdit<T>(before: T, edited: T, latest: T): T {
		return before === edited ? latest : edited
	}

	return {
		version: 1,
		starting: keepEdit(previous.starting, draft.starting, refreshed.starting),
		organizing: keepEdit(previous.organizing, draft.organizing, refreshed.organizing),
		estimating: keepEdit(previous.estimating, draft.estimating, refreshed.estimating),
		presentation: keepEdit(previous.presentation, draft.presentation, refreshed.presentation),
		show_effort: keepEdit(previous.show_effort, draft.show_effort, refreshed.show_effort),
	}
}

// Preserve server ordering and task identity. Only select which rows to display.
export function presentedTasks<T>(selected: readonly T[], profile: TaskSupportProfile): readonly T[] {
	return profile.presentation === 'checklist' ? selected : selected.slice(0, 1)
}
