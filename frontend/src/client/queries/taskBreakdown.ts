import {queryOptions} from '@tanstack/vue-query'
import {client} from '@/client/generated/client.gen'
import {contextMutationOptions} from './contextMutation'
import {invalidateTaskMembership} from './taskCache'

export const taskBreakdownKey = ['task-breakdown'] as const

interface BreakdownSummary {
	effort: number
	has_steps: boolean
}

export function taskBreakdownQuery(task: number, enabled: boolean) {
	return queryOptions({
		queryKey: [...taskBreakdownKey, task],
		enabled,
		queryFn: async ({signal}) => (await client.get<{200: BreakdownSummary}, unknown, true>({
			url: '/tasks/{task}/breakdown',
			path: {task},
			signal,
			throwOnError: true,
		})).data,
	})
}

export function saveTaskBreakdownOptions() {
	return contextMutationOptions({
		mutationFn: async ({task, steps}: {task: number, steps: {title: string, effort: number}[]}) =>
			(await client.post<{201: BreakdownSummary}, unknown, true>({
				url: '/tasks/{task}/breakdown',
				path: {task},
				body: {steps},
				headers: {'Content-Type': 'application/json'},
				throwOnError: true,
			})).data,
		onSuccess: (summary, {task}, queryClient) =>
			queryClient.setQueryData([...taskBreakdownKey, task], summary),
		onSettled: ({task}, queryClient) => invalidateTaskMembership(queryClient, task, 'active'),
	})
}
