import type {Task} from '@/client/generated'
import {client} from '@/client/generated/client.gen'
import {contextMutationOptions} from './contextMutation'
import {projectKeys} from './projects'
import {invalidateTaskMembership} from './taskCache'

interface SelfCareInput {
	title: string
	start_date: string
	end_date: string
	effort?: number
	repeat_after: number
}

export function createSelfCareTaskOptions() {
	return contextMutationOptions({
		mutationFn: async (body: SelfCareInput) => (await client.post<{201: Task}, unknown, true>({
			url: '/self-care/tasks',
			body,
			headers: {'Content-Type': 'application/json'},
			throwOnError: true,
		})).data,
		onSettled: async (_body, queryClient) => Promise.all([
			invalidateTaskMembership(queryClient, undefined, 'active'),
			queryClient.invalidateQueries({queryKey: projectKeys.list()}),
		]),
		toastError: () => false,
	})
}
