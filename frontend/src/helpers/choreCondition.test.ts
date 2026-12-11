import {describe, expect, it} from 'vitest'
import {choreCondition} from './choreCondition'

const day = 86400
const lastDone = new Date('2026-12-01T12:00:00Z')

describe('choreCondition', () => {
	it('is fresh in the first half of the interval', () => {
		expect(choreCondition(lastDone, 4 * day, new Date('2026-12-02T12:00:00Z'))).toBe('fresh')
	})

	it('is soon in the second half of the interval', () => {
		expect(choreCondition(lastDone, 4 * day, new Date('2026-12-04T12:00:00Z'))).toBe('soon')
	})

	it('is due once the interval has passed, however long ago', () => {
		expect(choreCondition(lastDone, 4 * day, new Date('2026-12-05T12:00:00Z'))).toBe('due')
		expect(choreCondition(lastDone, 4 * day, new Date('2027-03-05T12:00:00Z'))).toBe('due')
	})

	it('has no condition without an interval', () => {
		expect(choreCondition(lastDone, 0, new Date('2026-12-05T12:00:00Z'))).toBeNull()
	})
})
