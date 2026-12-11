import {parseDateOrNull} from '@/helpers/parseDateOrNull'
import {TASK_REPEAT_MODES} from '@/types/IRepeatMode'

export interface SelfCareRoutine {
	start_date?: string | null
	end_date?: string | null
	repeat_after?: number | null
	repeat_mode?: number | null
	done_at?: string | null
}

export interface SelfCareWindow {
	start: Date
	end: Date
	next: Date
}

function dateInMonth(anchor: Date, year: number, month: number): Date {
	const lastDay = new Date(year, month + 1, 0).getDate()
	return new Date(
		year, month, Math.min(anchor.getDate(), lastDay),
		anchor.getHours(), anchor.getMinutes(), anchor.getSeconds(), anchor.getMilliseconds(),
	)
}

function nextMonth(anchor: Date, after: Date): Date {
	const next = dateInMonth(anchor, after.getFullYear(), after.getMonth())
	return next > after ? next : dateInMonth(anchor, after.getFullYear(), after.getMonth() + 1)
}

function advance(after: Date, from: Date, intervalMs: number): Date {
	if (from >= after) {
		return new Date(from.getTime() + intervalMs)
	}
	const steps = Math.floor((after.getTime() - from.getTime()) / intervalMs) + 1
	return new Date(from.getTime() + steps * intervalMs)
}

/**
 * Projects the routine's current window, mirroring the server's planner (selfCareWindow in
 * pkg/models/task_plan.go). A window that passed without being done is simply gone.
 */
export function selfCareWindow(routine: SelfCareRoutine, now: Date): SelfCareWindow | null {
	const anchor = parseDateOrNull(routine.start_date)
	const anchorEnd = parseDateOrNull(routine.end_date)
	if (!anchor || !anchorEnd || anchorEnd <= anchor) {
		return null
	}
	const length = anchorEnd.getTime() - anchor.getTime()
	const repeatAfter = routine.repeat_after ?? 0
	const mode = routine.repeat_mode ?? TASK_REPEAT_MODES.REPEAT_MODE_DEFAULT
	const doneAt = parseDateOrNull(routine.done_at)

	if (mode === TASK_REPEAT_MODES.REPEAT_MODE_MONTH) {
		if (now >= anchor) {
			let start = dateInMonth(anchor, now.getFullYear(), now.getMonth())
			if (start > now) {
				start = dateInMonth(anchor, now.getFullYear(), now.getMonth() - 1)
			}
			return {start, end: new Date(start.getTime() + length), next: nextMonth(anchor, now)}
		}
		return {start: anchor, end: anchorEnd, next: nextMonth(anchor, anchor)}
	}

	if (repeatAfter <= 0) {
		return {start: anchor, end: anchorEnd, next: anchorEnd}
	}

	const interval = repeatAfter * 1000
	let start = anchor
	if (mode === TASK_REPEAT_MODES.REPEAT_MODE_FROM_CURRENT_DATE && doneAt) {
		const afterDone = new Date(doneAt.getTime() + interval)
		start = afterDone > start ? afterDone : start
	} else if (doneAt && start <= doneAt) {
		start = advance(doneAt, start, interval)
	}
	if (now >= start) {
		const phase = (now.getTime() - start.getTime()) % interval
		start = new Date(now.getTime() - phase)
	}
	return {start, end: new Date(start.getTime() + length), next: new Date(start.getTime() + interval)}
}

export function isWindowOpen(routine: SelfCareRoutine, now: Date): boolean {
	const window = selfCareWindow(routine, now)
	return window !== null && now >= window.start && now < window.end
}

/**
 * Builds today's window from two times of day, rolling the end to the next day when it is not
 * after the start (for example 22:00 to 01:00).
 */
export function windowFromTimes(day: Date, startTime: string, endTime: string): {start: Date, end: Date} | null {
	const parse = (value: string) => {
		const match = /^(\d{2}):(\d{2})$/.exec(value)
		return match ? [Number(match[1]), Number(match[2])] as const : null
	}
	const from = parse(startTime)
	const to = parse(endTime)
	if (!from || !to) {
		return null
	}
	const start = new Date(day.getFullYear(), day.getMonth(), day.getDate(), from[0], from[1])
	const end = new Date(day.getFullYear(), day.getMonth(), day.getDate(), to[0], to[1])
	if (end <= start) {
		end.setDate(end.getDate() + 1)
	}
	return {start, end}
}
