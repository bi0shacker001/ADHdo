import {queryOptions} from '@tanstack/vue-query'
import {taskPlanRead, type Task} from '@/client/generated'
import type {AccountIdentity} from './account'

export type PlanningTask = Task & {
	effort?: number | null
	recommend_after?: string | null
	room?: string | null
}

export interface TaskPlanItem {
	id: number
	project_id: number
	title: string
	effort: number
	deadline?: string
	recommended_at: string
	skip_until: string
	/** Nobody is assigned yet, so the person can claim it. */
	claimable?: boolean
	/** This unclaimed household chore is the person's share of today's chores. */
	shared_today?: boolean
}

interface TaskPlan {
	selected: TaskPlanItem[]
	conflicts: TaskPlanItem[]
	unfit: TaskPlanItem[]
	used: number
	done_today: number
}

export const taskPlanKey = ['task-plan'] as const

export function taskPlanQuery(budget: number | null, timezone: string, identity: AccountIdentity | null) {
	return queryOptions({
		// A still-mounted plan must not retain another session's data, even
		// when the new session has the same budget and timezone.
		queryKey: [...taskPlanKey, identity?.type ?? null, identity?.id ?? null, budget, timezone],
		enabled: budget !== null && identity !== null,
		queryFn: async ({signal}) => {
			if (identity === null) throw new Error('A task plan requires an account or link-share session.')
			if (budget === null) throw new Error('Set an effort budget before requesting a task plan.')
			const {data} = await taskPlanRead({query: {budget, timezone}, signal})
			return data as TaskPlan
		},
	})
}
