import {htmlToPreviewText} from '@/helpers/htmlToPreviewText'

export const MIN_EFFORT = 1
export const MAX_EFFORT = 20
export const MAX_STEP_TITLE = 1000

const EXPLICIT_STEP = /^\s*(?:[-*•]\s+|\d+[.)]\s+|\[ \]\s+)(.+)$/

export function stepsFromScope(scope: string): string[] {
	return scope.split('\n').flatMap(line => {
		const step = line.match(EXPLICIT_STEP)?.[1]?.trim()
		return step ? [step] : []
	})
}

export function stepsFromDescription(description: string): string[] {
	const document = new DOMParser().parseFromString(description, 'text/html')
	return Array.from(document.body.querySelectorAll('li')).flatMap(item => {
		if (item.closest('[data-checked="true"]')) {
			return []
		}
		const copy = item.cloneNode(true) as HTMLElement
		copy.querySelectorAll('ul, ol, script, style').forEach(node => node.remove())
		const step = copy.textContent?.trim()
		return step ? [step] : []
	})
}

export function estimateBreakdownEffort(title: string, description: string, scope: string, stepCount: number) {
	const descriptionText = htmlToPreviewText(description).trim()
	const words = [title, descriptionText, scope].join(' ').trim().split(/\s+/).filter(Boolean).length
	const hasDetails = Boolean(descriptionText || scope.trim())
	// Visible scope is a weak signal. Extra text or listed actions increase the estimate,
	// with one point per explicit action as a floor where the budget can accommodate it.
	const detailPoints = Math.min(4, Math.floor(words / 20))
	return {
		effort: Math.min(MAX_EFFORT, Math.max(stepCount, 2 + stepCount * 2 + detailPoints)),
		confidence: stepCount >= 2 ? 'medium' : 'low',
		missingContext: !hasDetails,
		detailPoints,
		stepCount,
	} as const
}

export function equalEffortSplit(total: number | null, count: number) {
	if (total === null || !Number.isInteger(total) || total < MIN_EFFORT || total > MAX_EFFORT) {
		return {effort: null, budgets: [], counts: []}
	}

	const budgets = Array.from({length: MAX_EFFORT}, (_, index) => index + 1)
		.filter(budget => Number.isInteger(count) && count > 0 && budget % count === 0)
	const counts = Array.from({length: total}, (_, index) => index + 1)
		.filter(candidate => total % candidate === 0)
	return {
		effort: budgets.includes(total) ? total / count : null,
		budgets,
		counts,
	}
}
