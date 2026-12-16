import {queryOptions} from '@tanstack/vue-query'
import {taskBreakdownCreate, taskBreakdownRead} from '@/client/generated'
import {contextMutationOptions} from './contextMutation'
import {invalidateTaskMembership, taskBreakdownKey} from './taskCache'

export function taskBreakdownQuery(task: number, enabled: boolean) {
	return queryOptions({
		queryKey: [...taskBreakdownKey, task],
		enabled,
		queryFn: async ({signal}) => (await taskBreakdownRead({
			path: {task},
			signal,
			throwOnError: true,
		})).data,
	})
}

export function saveTaskBreakdownOptions() {
	return contextMutationOptions({
		mutationFn: async ({task, steps}: {task: number, steps: {title: string, effort: number, depends_on?: number[], assignee_id?: number}[]}) =>
			(await taskBreakdownCreate({
				path: {task},
				body: {steps},
				throwOnError: true,
			})).data,
		onSuccess: (summary, {task}, queryClient) =>
			queryClient.setQueryData([...taskBreakdownKey, task], summary),
		onSettled: ({task}, queryClient) => invalidateTaskMembership(queryClient, task, 'active'),
	})
}
