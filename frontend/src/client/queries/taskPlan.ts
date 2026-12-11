import {queryOptions} from '@tanstack/vue-query'
import {taskPlanRead, type Task} from '@/client/generated'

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
}

interface TaskPlan {
	selected: TaskPlanItem[]
	conflicts: TaskPlanItem[]
	unfit: TaskPlanItem[]
	used: number
	done_today: number
}

export const taskPlanKey = ['task-plan'] as const

export function taskPlanQuery(budget: number | null, timezone: string) {
	return queryOptions({
		queryKey: [...taskPlanKey, budget, timezone],
		enabled: budget !== null,
		queryFn: async ({signal}) => {
			if (budget === null) throw new Error('Set an effort budget before requesting a task plan.')
			const {data} = await taskPlanRead({query: {budget, timezone}, signal})
			return data as TaskPlan
		},
	})
}
