<template>
	<div>
		<Message
			v-if="errorMessage"
			variant="danger"
		>
			{{ errorMessage }}
		</Message>
		<Message v-if="redirectedToApp">
			{{ $t('user.auth.oauthRedirectedToApp') }}
		</Message>
		<Message v-else-if="cancelled">
			{{ $t('user.auth.oauthCancelled') }}
		</Message>
		<div
			v-else-if="canConsent"
			class="oauth-consent"
		>
			<h2>{{ $t('user.auth.oauthConsentTitle') }}</h2>
			<p>
				{{ $t('user.auth.oauthConsentBody', {client: clientId, server: serverUrl, username: expectedUsername}) }}
			</p>
			<div class="is-flex is-justify-content-flex-end">
				<XButton
					variant="tertiary"
					:disabled="pending"
					@click="cancel"
				>
					{{ $t('user.auth.oauthCancel') }}
				</XButton>
				<XButton
					class="ml-2"
					:loading="pending"
					:disabled="pending"
					@click="authorize"
				>
					{{ $t('user.auth.oauthConnect') }}
				</XButton>
			</div>
		</div>
	</div>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useRoute} from 'vue-router'
import {useI18n} from 'vue-i18n'

import {getErrorText} from '@/message'
import Message from '@/components/misc/Message.vue'
import XButton from '@/components/input/Button.vue'
import {oauthAuthorize} from '@/client/generated'
import {useAuthStore} from '@/stores/auth'
import {useConfigStore} from '@/stores/config'

defineOptions({name: 'OAuthAuthorize'})

const {t} = useI18n({useScope: 'global'})
const route = useRoute()
const authStore = useAuthStore()
const configStore = useConfigStore()

const pending = ref(false)
const errorMessage = ref('')
const redirectedToApp = ref(false)
const cancelled = ref(false)

const requiredParams = [
	'response_type',
	'client_id',
	'redirect_uri',
	'code_challenge',
	'code_challenge_method',
] as const

const q = (v: unknown) => typeof v === 'string' ? v : undefined

const missing = requiredParams.filter(p => !route.query[p])
if (missing.length > 0) {
	errorMessage.value = t('user.auth.oauthMissingParams', {params: missing.join(', ')})
}

// The account the user sees on the consent screen; the code is only issued for it.
const expectedUsername = authStore.info?.username ?? ''
const expectedIdentity = authStore.identityKey
const clientId = q(route.query.client_id) ?? ''
const serverUrl = configStore.apiBase
const expectedIssuer = configStore.oauth_issuer
const consentRoute = route.fullPath
const authorizationRequest = {
	response_type: q(route.query.response_type),
	client_id: q(route.query.client_id),
	redirect_uri: q(route.query.redirect_uri),
	state: q(route.query.state),
	code_challenge: q(route.query.code_challenge),
	code_challenge_method: q(route.query.code_challenge_method),
}
const identityUnchanged = () => authStore.authenticated && authStore.identityKey === expectedIdentity &&
	authStore.info?.username === expectedUsername && configStore.apiBase === serverUrl &&
	configStore.oauth_issuer === expectedIssuer && route.fullPath === consentRoute
const canConsent = computed(() => missing.length === 0 && expectedUsername !== '' && !errorMessage.value && !cancelled.value)

if (missing.length === 0 && expectedUsername === '') {
	errorMessage.value = t('user.auth.oauthIdentityChanged')
}

function cancel() {
	cancelled.value = true
}

async function authorize() {
	if (pending.value || !canConsent.value) return
	pending.value = true
	errorMessage.value = ''

	try {
		if (!identityUnchanged()) {
			throw new Error(t('user.auth.oauthIdentityChanged'))
		}

		const response = await oauthAuthorize({body: authorizationRequest})

		const {code, redirect_uri, state, iss} = response.data

		if (!redirect_uri || !code) throw new Error('Authorization response is incomplete')

		// The account may have changed while the request was in flight.
		if (!identityUnchanged()) {
			throw new Error(t('user.auth.oauthIdentityChanged'))
		}

		// Issuer comes only from the server response and the server config, never from the request.
		if (expectedIssuer && iss !== expectedIssuer) {
			throw new Error(t('user.auth.oauthIssuerMismatch'))
		}

		const redirectUrl = new URL(redirect_uri)
		redirectUrl.searchParams.set('code', code)
		if (state) {
			redirectUrl.searchParams.set('state', state)
		}
		if (iss) {
			redirectUrl.searchParams.set('iss', iss)
		}

		redirectedToApp.value = true

		window.location.href = redirectUrl.toString()
	} catch (e) {
		errorMessage.value = getErrorText(e)
		pending.value = false
	}
}
</script>
