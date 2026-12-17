package io.github.superfive666.catanisland.data.net

import java.io.IOException
import okhttp3.Interceptor
import okhttp3.Response

/**
 * Debug-only request log: method, path, status and latency. It never reads headers, bodies or query strings, so
 * bearer tokens, ID tokens, room passwords and session responses cannot reach logcat.
 */
class SafeLoggingInterceptor(private val log: (String) -> Unit) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request()
        val line = "${request.method} ${request.url.encodedPath}"
        val start = System.nanoTime()
        val response = try {
            chain.proceed(request)
        } catch (e: IOException) {
            log("$line -> ${e.javaClass.simpleName}")
            throw e
        }
        log("$line -> ${response.code} (${(System.nanoTime() - start) / NANOS_PER_MILLI}ms)")
        return response
    }

    private companion object {
        const val NANOS_PER_MILLI = 1_000_000
    }
}
