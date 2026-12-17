package io.github.superfive666.catanisland.ui.login

import android.annotation.SuppressLint
import android.content.Context
import androidx.credentials.CredentialManager
import androidx.credentials.CustomCredential
import androidx.credentials.GetCredentialRequest
import androidx.credentials.exceptions.GetCredentialCancellationException
import androidx.credentials.exceptions.GetCredentialException
import androidx.credentials.exceptions.NoCredentialException
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.google.android.libraries.identity.googleid.GetSignInWithGoogleOption
import com.google.android.libraries.identity.googleid.GoogleIdTokenCredential
import com.google.android.libraries.identity.googleid.GoogleIdTokenParsingException
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.CatIslandRepository
import io.github.superfive666.catanisland.data.net.ApiClient
import io.github.superfive666.catanisland.data.net.AuthConfig
import io.github.superfive666.catanisland.domain.ProfileInput
import io.github.superfive666.catanisland.ui.common.CommandRunner
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.common.UiText
import io.github.superfive666.catanisland.ui.common.UserFacingException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

/** Login options as loaded from `GET /api/v1/auth/config`. */
sealed interface LoginOptions {
    data object Loading : LoginOptions
    data class Ready(val config: AuthConfig) : LoginOptions {
        /** Google sign-in is configured on the server (its web client id is the Credential Manager audience). */
        val google: Boolean get() = config.googleClientId.isNotEmpty()
    }
    data object Failed : LoginOptions
}

/** Login: loads the server's options, runs Google sign-in through Credential Manager, or dev login. */
class LoginViewModel(private val repo: CatIslandRepository, private val api: ApiClient) : ViewModel() {
    private val _options = MutableStateFlow<LoginOptions>(LoginOptions.Loading)
    private val _username = MutableStateFlow("")
    private val runner = CommandRunner(viewModelScope)

    /** Server login options. */
    val options: StateFlow<LoginOptions> = _options.asStateFlow()

    /** Dev username as typed (already cleaned). */
    val username: StateFlow<String> = _username.asStateFlow()

    /** Busy flag and last error. */
    val command: StateFlow<CommandState> = runner.state

    init {
        loadOptions()
    }

    /** (Re)loads the server's login options. */
    fun loadOptions() {
        _options.value = LoginOptions.Loading
        viewModelScope.launch {
            _options.value = try {
                LoginOptions.Ready(api.authConfig())
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                LoginOptions.Failed
            }
        }
    }

    /** Dev username input; lowercased, characters the server would reject are dropped. */
    fun onUsername(value: String) {
        _username.value = ProfileInput.cleanUsername(value)
    }

    /** Dev login with the typed username. */
    fun loginDev() {
        val name = _username.value
        if (!ProfileInput.isValidUsername(name)) {
            runner.fail(UiText(R.string.login_username_rule))
            return
        }
        runner.run({ repo.loginDev(name) })
    }

    /**
     * Google sign-in: Credential Manager shows the account picker for the server's web client id (the audience the
     * server verifies) and returns a Google ID token, which the server exchanges for a session.
     */
    // Lint cannot see the GoogleIdTokenCredential.createFrom call inside the lambda below.
    @SuppressLint("CredentialManagerSignInWithGoogle")
    fun loginGoogle(activityContext: Context) {
        val ready = _options.value as? LoginOptions.Ready ?: return
        if (!ready.google) return
        runner.run({
            val option = GetSignInWithGoogleOption.Builder(ready.config.googleClientId).build()
            val request = GetCredentialRequest.Builder().addCredentialOption(option).build()
            val result = try {
                CredentialManager.create(activityContext).getCredential(activityContext, request)
            } catch (e: GetCredentialCancellationException) {
                return@run
            } catch (e: NoCredentialException) {
                throw UserFacingException(UiText(R.string.login_google_no_account))
            } catch (e: GetCredentialException) {
                throw UserFacingException(UiText(R.string.login_google_failed))
            }
            val credential = result.credential
            if (credential !is CustomCredential ||
                credential.type != GoogleIdTokenCredential.TYPE_GOOGLE_ID_TOKEN_CREDENTIAL
            ) {
                throw UserFacingException(UiText(R.string.login_google_failed))
            }
            val idToken = try {
                GoogleIdTokenCredential.createFrom(credential.data).idToken
            } catch (e: GoogleIdTokenParsingException) {
                throw UserFacingException(UiText(R.string.login_google_failed))
            }
            repo.loginGoogle(idToken)
        })
    }
}
