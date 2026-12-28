import {queryOptions} from '@tanstack/vue-query'
import {userExportStatus, userExportRequest, userExportDownload, type UserExportStatus} from '@/client/generated'
import {expectBlob} from './blobResponse'
import {contextMutationOptions} from './contextMutation'
import {useSecretMutation} from './secretMutation'
import {downloadBlob} from '@/helpers/downloadBlob'
import {i18n} from '@/i18n'

export type ExportReauthentication = {password: string, totp_passcode?: string}

export const exportKeys = {status: ['data-export'] as const}

export function dataExportQuery() {
	return queryOptions({
		queryKey: exportKeys.status,
		queryFn: async ({signal}): Promise<UserExportStatus | null> => (await userExportStatus({signal})).data ?? null,
		// Export completes server-side; a remount must not serve a pre-completion status.
		staleTime: 0,
	})
}

export function requestExportMutationOptions() {
	return contextMutationOptions({
		mutationFn: async (credentials: ExportReauthentication) => (await userExportRequest({body: credentials})).data,
		onSettled: (_input, client) => client.invalidateQueries({queryKey: exportKeys.status}),
		successMessage: () => i18n.global.t('user.export.success'),
	})
}

export function useRequestExportMutation() {
	return useSecretMutation(requestExportMutationOptions())
}

export function downloadExportMutationOptions() {
	return contextMutationOptions({
		mutationFn: async (credentials: ExportReauthentication) => {
			const {data} = await userExportDownload({body: credentials, parseAs: 'blob'})
			return expectBlob(data, 'Export')
		},
		onSuccess: blob => downloadBlob(URL.createObjectURL(blob), 'vikunja-export.zip'),
	})
}

export function useDownloadExportMutation() {
	return useSecretMutation(downloadExportMutationOptions())
}
