import {describe, expect, it} from 'vitest'
import {normalizeTaskSupport, presentedTasks} from './taskSupport'

describe('task support preferences', () => {
	it('preserves the original Home defaults when absent, cleared or unrecognized', () => {
		const expected = {
			version: 1, starting: 'unanswered', organizing: 'unanswered', estimating: 'unanswered',
			presentation: 'next', show_effort: true,
		}
		for (const input of [undefined, null, [], 42, 'profile', {}, {version: 2, presentation: 'checklist'}]) {
			expect(normalizeTaskSupport(input)).toEqual(expected)
		}
	})

	it('validates answers and presentation independently and drops unexpected data', () => {
		expect(normalizeTaskSupport({
			version: 1, starting: 'harder', organizing: 'easier', estimating: 'other',
			presentation: 'checklist', show_effort: false, diagnosis: 'not a preference',
		})).toEqual({
			version: 1, starting: 'harder', organizing: 'easier', estimating: 'unanswered',
			presentation: 'checklist', show_effort: false,
		})
	})

	it('does not change presentation or any task data based on reported difficulty', () => {
		const tasks = Object.freeze([
			Object.freeze({id: 42, deadline: '2026-12-27T10:00:00Z', effort: 2}),
			Object.freeze({id: 3, deadline: null, effort: 1}),
		])
		const reported = normalizeTaskSupport({version: 1, starting: 'harder', estimating: 'easier'})
		expect(reported.presentation).toBe('next')
		expect(presentedTasks(tasks, reported)).toEqual([tasks[0]])
		expect(presentedTasks(tasks, normalizeTaskSupport({...reported, presentation: 'checklist'}))).toBe(tasks)
		expect(tasks[0].deadline).toBe('2026-12-27T10:00:00Z')
		expect(presentedTasks([], reported)).toEqual([])
	})
})
