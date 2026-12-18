package io.github.superfive666.catanisland.i18n

import android.content.Context
import android.content.ContextWrapper
import android.content.res.Configuration
import android.content.res.Resources
import android.os.LocaleList
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext

/**
 * Shows [content] in [language] without restarting the activity: `stringResource` and friends read
 * [LocalContext]'s resources, so both locals are replaced by ones carrying the chosen locale. The context stays the
 * activity underneath (sharing and sign-in still start activities from it); only its resources change. The tree's
 * shape is the same for every language, so switching keeps all remembered state.
 */
@Composable
fun ProvideLanguage(language: AppLanguage, content: @Composable () -> Unit) {
    val context = LocalContext.current
    val configuration = LocalConfiguration.current
    val locale = language.locale
    val localized = remember(configuration, locale) {
        if (locale == null) {
            configuration
        } else {
            Configuration(configuration).apply { setLocales(LocaleList(locale)) }
        }
    }
    val localizedContext = remember(context, localized) {
        if (localized === configuration) context else LocalizedContext(context, localized)
    }
    CompositionLocalProvider(
        LocalContext provides localizedContext,
        LocalConfiguration provides localized,
        content = content,
    )
}

/** [base] answering with resources for [configuration]; everything else (activities, services) goes to [base]. */
private class LocalizedContext(base: Context, configuration: Configuration) : ContextWrapper(base) {
    private val localized: Resources = base.createConfigurationContext(configuration).resources

    override fun getResources(): Resources = localized
}
