const API_PATH = /(?:^|\/)api\/v[12](?:\/|$)/
const STATIC_DIRS = ['assets/', 'images/icons/']
const STATIC_FILES = ['favicon.ico']

/** API v1/v2 on any origin, for any path suffix. */
export function isApiUrl(url: URL): boolean {
	return API_PATH.test(url.pathname)
}

/**
 * Same-origin static asset under the app base. `base` must end with a slash,
 * `workboxDir` is the workbox version directory name, e.g. `workbox-v7.0.0`.
 */
export function isStaticAssetUrl(url: URL, origin: string, base: string, workboxDir: string): boolean {
	if (url.origin !== origin || isApiUrl(url) || !url.pathname.startsWith(base)) {
		return false
	}
	const rel = url.pathname.slice(base.length)
	return STATIC_DIRS.some(d => rel.startsWith(d) && rel.length > d.length) ||
		rel.startsWith(`${workboxDir}/`) ||
		STATIC_FILES.includes(rel)
}
