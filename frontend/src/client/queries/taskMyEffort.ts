import {queryOptions} from '@tanstack/vue-query'
import {taskMyEffortRead, taskMyEffortUpdate, type MyTaskEffort as MyTaskEffortResponse} from '@/client/generated'
import {contextMutationOptions} from './contextMutation'
import {invalidateTaskMembership} from './taskCache'

export const taskMyEffortKey = ['task-my-effort'] as const

export interface MyTaskEffort {
	effort: number | null
	default: number | null
	personal: boolean
	// True for whoever sized the task first: their changes update the shared value.
	sets_default: boolean
}

function normalize(data: MyTaskEffortResponse): MyTaskEffort {
	return {
		effort: data.effort ?? null,
		default: data.default ?? null,
		personal: data.personal ?? false,
		sets_default: data.sets_default ?? false,
	}
}

export function taskMyEffortQuery(task: number, enabled: boolean) {
	return queryOptions({
		queryKey: [...taskMyEffortKey, task],
		enabled,
		queryFn: async ({signal}): Promise<MyTaskEffort> => normalize((await taskMyEffortRead({
			path: {task},
			signal,
			throwOnError: true,
		})).data),
	})
}

// On an unsized task this sets the shared default; otherwise it keeps a value for you only.
// Zero goes back to the shared default.
export function setMyTaskEffortOptions() {
	return contextMutationOptions({
		mutationFn: async ({task, effort}: {task: number, effort: number}): Promise<MyTaskEffort> => normalize((await taskMyEffortUpdate({
			path: {task},
			body: {effort},
			throwOnError: true,
		})).data),
		onSuccess: (mine, {task}, client) => client.setQueryData([...taskMyEffortKey, task], mine),
		// Sizing an unsized task changes its shared effort, which lists and the plan show.
		onSettled: ({task}, client) => invalidateTaskMembership(client, task, 'active'),
	})
}
