import {describe, expect, it} from 'vitest'
import {endOfLocalDay} from './unsizedTasks'

describe('endOfLocalDay', () => {
	it('schedules a picked day for the end of that local day', () => {
		const date = endOfLocalDay('2026-12-12')
		expect(date?.getFullYear()).toBe(2026)
		expect(date?.getMonth()).toBe(11)
		expect(date?.getDate()).toBe(12)
		expect(date?.getHours()).toBe(23)
		expect(date?.getMinutes()).toBe(59)
	})

	it('ignores an empty or malformed value', () => {
		expect(endOfLocalDay('')).toBeNull()
		expect(endOfLocalDay('12/12/2026')).toBeNull()
	})
})
