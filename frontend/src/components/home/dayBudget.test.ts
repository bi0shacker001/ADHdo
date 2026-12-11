import {describe, expect, it} from 'vitest'
import {budgetForDay, DEFAULT_DAY_BUDGET, localDateKey, lowDayBudget, weekdayBudget} from './dayBudget'

const thursday = new Date(2026, 11, 10, 9, 0)

describe('day budget', () => {
	it('falls back to the default when nothing is set', () => {
		expect(budgetForDay({}, thursday)).toEqual({budget: DEFAULT_DAY_BUDGET, changedToday: false, low: false})
	})

	it('uses the weekday default', () => {
		expect(weekdayBudget({effort_budgets: {'4': 6}}, thursday)).toBe(6)
		expect(budgetForDay({effort_budgets: {'4': 6}}, thursday).budget).toBe(6)
	})

	it('lets a change for today win, but only today', () => {
		const settings = {effort_budgets: {'4': 6, '5': 6}, effort_budget_today: {date: localDateKey(thursday), budget: 2, low: true}}
		expect(budgetForDay(settings, thursday)).toEqual({budget: 2, changedToday: true, low: true})
		expect(budgetForDay(settings, new Date(2026, 11, 11, 9, 0))).toEqual({budget: 6, changedToday: false, low: false})
	})

	it('halves the usual budget on a low day, keeping at least one point', () => {
		expect(lowDayBudget(6)).toBe(3)
		expect(lowDayBudget(1)).toBe(1)
		expect(lowDayBudget(0)).toBe(1)
	})
})
