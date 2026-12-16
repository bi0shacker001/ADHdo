import {describe, expect, it} from 'vitest'
import {deadlineText} from './deadlineText'

const t = (key: string, values: Record<string, unknown>) => `${key}:${values.date}`
const now = new Date('2026-12-11T15:00:00Z')

describe('deadlineText', () => {
	it('states an upcoming deadline', () => {
		expect(deadlineText(t, '2026-12-12T15:00:00Z', now)).toBe('task.plan.deadline:Dec 12')
	})

	it('states a past deadline as a fact', () => {
		expect(deadlineText(t, '2026-12-09T15:00:00Z', now)).toBe('task.plan.wasDue:Dec 9')
	})
})
