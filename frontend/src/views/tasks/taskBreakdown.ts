import {htmlToPreviewText} from '@/helpers/htmlToPreviewText'

export const MIN_EFFORT = 1
export const MAX_EFFORT = 20
export const MAX_BREAKDOWN_STEPS = 100
export const MAX_STEP_TITLE = 1000

// The top of the scale is how long the task takes at the person's sustained good-day pace.
const MORE_THAN_GOOD_DAY = /\b(?:more than (?:a|one) (?:full |good )?day|(?:two|three|four|five|six|seven|eight|nine|ten|[2-9]|[1-9][0-9]+) (?:full |good )?days|multiple days|several days|multi[- ]day|(?:one|two|three|several|[1-9][0-9]*) (?:weeks?|months?))\b/i
const ENTIRE_GOOD_DAY = /\b(?:entire|whole|full) (?:good )?day\b/i

const EXPLICIT_STEP = /^\s*(?:[-*•]\s+|\d+[.)]\s+|\[ \]\s+)(.+)$/

// Offer a reversible starting action for recognizable prose. Keep the
// generic clarification for titles where a useful action cannot be inferred.
export function firstStepFromProse(title: string, scope: string) {
	for (const source of [scope, title]) {
		const match = source.trim().match(/^(clean|tidy|organize|sort|write|draft)\s+([^\n.!?]+)/i)
		if (!match) continue

		const action = match[1]?.toLowerCase()
		const subject = match[2]?.split(/\s+(?:after|before|when|only|but|because)\b|[,;]/i)[0]?.trim()
		if (!subject || subject.length > 120) continue

		if (action === 'clean' || action === 'tidy') {
			return {kind: 'clearFirstSurface', subject} as const
		}
		if (action === 'organize' || action === 'sort') {
			return {kind: 'gatherFirstGroup', subject} as const
		}
		return {kind: 'outlineFirst', subject} as const
	}
	return null
}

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
	const text = [title, descriptionText, scope].join(' ')
	const words = text.trim().split(/\s+/).filter(Boolean).length
	const hasDetails = Boolean(descriptionText || scope.trim())
	// Visible scope is a weak signal. Extra text or listed actions increase the estimate.
	const detailPoints = Math.min(4, Math.floor(words / 20))
	const suggestedEffort = ENTIRE_GOOD_DAY.test(text) ? MAX_EFFORT : 2 + stepCount * 2 + detailPoints
	return {
		effort: MORE_THAN_GOOD_DAY.test(text) || suggestedEffort > MAX_EFFORT ? null : suggestedEffort,
		confidence: stepCount >= 2 ? 'medium' : 'low',
		missingContext: !hasDetails,
		detailPoints,
		stepCount,
	} as const
}

// These signals approximate the time one step takes at a sustained good-day pace.
const STEP_DIFFICULTY_SIGNALS = {
	quick: /\b(?:quick|spot[- ]clean|wipe|dust|tidy)\b/i,
	multiple: /\b(?:all|every|several|both|multiple)\b|\b(?:[2-9]|[1-9][0-9]+)\s+\p{L}/iu,
	detailed: /\b(?:scrub|deep[- ]clean|degrease|disinfect|sort|repair|assemble)\b/i,
	difficult: /\b(?:heavy|stuck|cluttered|crowded|hard to reach|move furniture|greasy|dried[- ]on)\b/i,
}

export function estimateStepDifficulty(title: string, conditions: string) {
	const text = [title, conditions].join(' ')
	const signals = Object.entries(STEP_DIFFICULTY_SIGNALS)
		.filter(([, pattern]) => pattern.test(text))
		.map(([signal]) => signal)
	const approximateEffort = 3
		- Number(signals.includes('quick'))
		+ 2 * Number(signals.includes('multiple'))
		+ 3 * Number(signals.includes('detailed'))
		+ 4 * Number(signals.includes('difficult'))

	return {
		effort: MORE_THAN_GOOD_DAY.test(text)
			? null
			: ENTIRE_GOOD_DAY.test(text) ? MAX_EFFORT : Math.max(MIN_EFFORT, approximateEffort),
		signals,
	}
}
