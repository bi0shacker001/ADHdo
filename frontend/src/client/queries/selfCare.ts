import {selfCareTasksCreate, type SelfCareTasksCreateRequestWritable} from '@/client/generated'
import {contextMutationOptions} from './contextMutation'
import {projectKeys} from './projects'
import {invalidateTaskMembership} from './taskCache'

export function createSelfCareTaskOptions() {
	return contextMutationOptions({
		mutationFn: async (body: SelfCareTasksCreateRequestWritable) =>
			(await selfCareTasksCreate({body, throwOnError: true})).data,
		onSettled: async (_body, queryClient) => Promise.all([
			invalidateTaskMembership(queryClient, undefined, 'active'),
			queryClient.invalidateQueries({queryKey: projectKeys.list()}),
		]),
		toastError: () => false,
	})
}
