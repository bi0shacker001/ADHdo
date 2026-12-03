import {queryOptions} from '@tanstack/vue-query'
import {client} from '@/client/generated/client.gen'
import type {Task} from '@/client/generated'

export type PlanningTask = Task & {
	effort?: number | null
	recommend_after?: string | null
}

export interface TaskPlanItem {
	id: number
	project_id: number
	title: string
	effort: number
	deadline?: string
	recommended_at: string
	skip_until: string
}

interface TaskPlan {
	selected: TaskPlanItem[]
	conflicts: TaskPlanItem[]
	unfit: TaskPlanItem[]
	used: number
}

export const taskPlanKey = ['task-plan'] as const

export function taskPlanQuery(budget: number | null, timezone: string) {
	return queryOptions({
		queryKey: [...taskPlanKey, budget, timezone],
		enabled: budget !== null,
		queryFn: async ({signal}) => (await client.get<{200: TaskPlan}, unknown, true>({
			url: '/task-plan',
			query: {budget, timezone},
			signal,
			throwOnError: true,
		})).data,
	})
}
