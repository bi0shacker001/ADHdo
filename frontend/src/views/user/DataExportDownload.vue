<template>
	<div class="content">
		<h1>{{ $t('user.export.downloadTitle') }}</h1>
		<template v-if="isLocalUser">
			<p>{{ $t('user.export.descriptionPasswordRequired') }}</p>
			<FormField
				id="currentPasswordDataExport"
				ref="passwordInput"
				v-model="password"
				:label="$t('user.settings.currentPassword')"
				:class="{'is-danger': errPasswordRequired}"
				:placeholder="$t('user.settings.currentPasswordPlaceholder')"
				type="password"
				:error="errPasswordRequired ? $t('user.deletion.passwordRequired') : null"
				@keyup="() => errPasswordRequired = password === ''"
			/>
			<FormField
				id="totpDataExport"
				v-model="totpPasscode"
				:label="$t('user.export.passcodeIfEnabled')"
				autocomplete="one-time-code"
				inputmode="numeric"
				type="text"
			/>
		</template>
		<Message v-else>
			{{ $t('user.export.externalUnavailable') }}
		</Message>

		<XButton
			v-focus
			:loading="downloadMutation.isPending.value"
			:disabled="!isLocalUser || downloadMutation.isPending.value"
			class="mbs-4 mie-4"
			@click="download()"
		>
			{{ $t('misc.download') }}
		</XButton>
		<XButton
			class="mbs-4"
			:to="{name:'user.settings.data-export'}"
			variant="tertiary"
		>
			{{ $t('user.export.requestNew') }}
		</XButton>
	</div>
</template>

<script setup lang="ts">
import {ref, computed} from 'vue'
import {useDownloadExportMutation} from '@/client/queries/dataExport'
import FormField from '@/components/input/FormField.vue'
import Message from '@/components/misc/Message.vue'
import {useAuthStore} from '@/stores/auth'

const downloadMutation = useDownloadExportMutation()
const password = ref('')
const totpPasscode = ref('')
const errPasswordRequired = ref(false)
const passwordInput = ref<InstanceType<typeof FormField>>()

const authStore = useAuthStore()
const isLocalUser = computed(() => authStore.info?.is_local_user)

async function download() {
	if (!isLocalUser.value || downloadMutation.isPending.value) return
	if (password.value === '') {
		errPasswordRequired.value = true
		passwordInput.value?.focus()
		return
	}

	try {
		await downloadMutation.mutateAsync({password: password.value, totp_passcode: totpPasscode.value || undefined})
	} catch {
		return
	} finally {
		password.value = ''
		totpPasscode.value = ''
	}
}
</script>
