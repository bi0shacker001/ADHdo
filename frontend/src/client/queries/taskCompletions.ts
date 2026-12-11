import {queryOptions} from '@tanstack/vue-query'
import {taskCompletionsList} from '@/client/generated'

export const taskCompletionsKey = ['task-completions'] as const

export function taskCompletionsQuery(task: number, enabled: boolean) {
	return queryOptions({
		queryKey: [...taskCompletionsKey, task],
		enabled,
		queryFn: async ({signal}) => (await taskCompletionsList({
			path: {task},
			signal,
			throwOnError: true,
		})).data.items,
	})
}
