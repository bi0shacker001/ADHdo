import {describe, expect, it} from 'vitest'
import {isWindowOpen, selfCareWindow, windowFromTimes} from './selfCareWindow'

const daily = {
	start_date: new Date(2026, 11, 1, 7, 0).toISOString(),
	end_date: new Date(2026, 11, 1, 9, 0).toISOString(),
	repeat_after: 86400,
	repeat_mode: 0,
}

describe('selfCareWindow', () => {
	it('is open during today\'s window of a daily routine', () => {
		expect(isWindowOpen(daily, new Date(2026, 11, 11, 8, 0))).toBe(true)
	})

	it('is closed outside today\'s window, and a missed window does not carry over', () => {
		expect(isWindowOpen(daily, new Date(2026, 11, 11, 10, 0))).toBe(false)
		expect(isWindowOpen(daily, new Date(2026, 11, 12, 6, 59))).toBe(false)
	})

	it('waits for the next window once today\'s is done', () => {
		const done = {...daily, done_at: new Date(2026, 11, 11, 7, 30).toISOString()}
		const window = selfCareWindow(done, new Date(2026, 11, 11, 8, 0))
		expect(window?.start.getDate()).toBe(12)
		expect(isWindowOpen(done, new Date(2026, 11, 11, 8, 0))).toBe(false)
		expect(isWindowOpen(done, new Date(2026, 11, 12, 8, 0))).toBe(true)
	})

	it('treats a one-time routine as its own dates', () => {
		const once = {...daily, repeat_after: 0}
		expect(isWindowOpen(once, new Date(2026, 11, 1, 8, 0))).toBe(true)
		expect(isWindowOpen(once, new Date(2026, 11, 2, 8, 0))).toBe(false)
	})

	it('repeats monthly on the same day', () => {
		const monthly = {...daily, repeat_after: 0, repeat_mode: 1}
		expect(isWindowOpen(monthly, new Date(2027, 0, 1, 8, 0))).toBe(true)
		expect(isWindowOpen(monthly, new Date(2027, 0, 2, 8, 0))).toBe(false)
	})

	it('has no window without valid dates', () => {
		expect(selfCareWindow({start_date: null, end_date: null}, new Date())).toBeNull()
	})
})

describe('windowFromTimes', () => {
	it('builds a window on the given day', () => {
		const window = windowFromTimes(new Date(2026, 11, 11), '07:00', '09:30')
		expect(window?.start).toEqual(new Date(2026, 11, 11, 7, 0))
		expect(window?.end).toEqual(new Date(2026, 11, 11, 9, 30))
	})

	it('rolls an end before the start to the next day', () => {
		const window = windowFromTimes(new Date(2026, 11, 11), '22:00', '01:00')
		expect(window?.end).toEqual(new Date(2026, 11, 12, 1, 0))
	})

	it('rejects a malformed time', () => {
		expect(windowFromTimes(new Date(2026, 11, 11), '7am', '09:00')).toBeNull()
	})
})
