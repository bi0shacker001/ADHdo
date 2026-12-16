<template>
	<section v-if="identity" class="content" :aria-busy="isPending">
		<h1>{{ t('companion.title') }}</h1>
		<p>{{ t('companion.description') }}</p>
		<fieldset class="mbs-4" :disabled="isPending">
			<div v-if="preference.enabled" class="field">
				<label for="companion-personality" class="label">{{ t('companion.personality') }}</label>
				<div class="select">
					<select id="companion-personality" :value="preference.personality" @change="selectPersonality">
						<option value="quiet">{{ t('companion.quiet') }}</option>
						<option value="warm">{{ t('companion.warm') }}</option>
					</select>
				</div>
			</div>
			<XButton v-if="preference.enabled" class="mie-2" @click="paused = true">
				{{ t('companion.checkIn') }}
			</XButton>
			<XButton variant="secondary" @click="toggleCompanion">
				{{ t(preference.enabled ? 'companion.disable' : 'companion.enable') }}
			</XButton>
		</fieldset>
		<p role="status" class="mbs-4">
			{{ preference.enabled && paused ? t(preference.personality === 'warm' ? 'companion.warmResponse' : 'companion.quietResponse') : '' }}
		</p>
	</section>
</template>

<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {useI18n} from 'vue-i18n'

import XButton from '@/components/input/Button.vue'
import {useUpdateFrontendSettingsMutation} from '@/client/queries/account'
import {useTitle} from '@/composables/useTitle'
import {useAuthStore} from '@/stores/auth'

const {t} = useI18n()
useTitle(() => t('companion.title'))

const auth = useAuthStore()
const {mutate, isPending} = useUpdateFrontendSettingsMutation()
const paused = ref(false)
const identity = computed(() => {
	const session = auth.session
	return session && auth.currentAccount ? {id: session.id, type: session.type} : null
})

const preference = computed(() => {
	const stored = auth.settings.frontend_settings.companion
	return {
		enabled: stored?.enabled === true,
		personality: stored?.personality === 'warm' ? 'warm' as const : 'quiet' as const,
	}
})

watch(() => auth.session?.id, () => { paused.value = false })

function save(enabled: boolean, personality: 'quiet' | 'warm') {
	if (identity.value && !isPending.value) {
		mutate({...identity.value, frontendSettings: {companion: {enabled, personality}}})
	}
}

function toggleCompanion() {
	paused.value = false
	save(!preference.value.enabled, preference.value.personality)
}

function selectPersonality(event: Event) {
	const personality = (event.target as HTMLSelectElement).value === 'warm' ? 'warm' : 'quiet'
	save(true, personality)
}
</script>
