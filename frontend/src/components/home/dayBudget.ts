export interface TodayBudget {
	date: string
	budget: number
	low?: boolean
}

export interface BudgetSettings {
	effort_budgets?: Partial<Record<string, number>> | null
	effort_budget_today?: TodayBudget | null
}

export const DEFAULT_DAY_BUDGET = 3

export function localDateKey(date: Date): string {
	const month = String(date.getMonth() + 1).padStart(2, '0')
	const day = String(date.getDate()).padStart(2, '0')
	return `${date.getFullYear()}-${month}-${day}`
}

function validBudget(value: unknown): value is number {
	return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0
}

/** The person's usual budget for this weekday, before any change for today. */
export function weekdayBudget(settings: BudgetSettings, now: Date): number {
	const value = settings.effort_budgets?.[String(now.getDay())]
	return validBudget(value) ? value : DEFAULT_DAY_BUDGET
}

/**
 * Today's budget: a change made for today wins, then the weekday default.
 * A change saved on an earlier day no longer applies, so every day starts fresh.
 */
export function budgetForDay(settings: BudgetSettings, now: Date): {budget: number, changedToday: boolean, low: boolean} {
	const today = settings.effort_budget_today
	if (today && today.date === localDateKey(now) && validBudget(today.budget)) {
		return {budget: today.budget, changedToday: true, low: today.low === true}
	}
	return {budget: weekdayBudget(settings, now), changedToday: false, low: false}
}

/** A low day keeps about half the usual budget, and never less than one point. */
export function lowDayBudget(usual: number): number {
	return Math.max(1, Math.floor(usual / 2))
}
