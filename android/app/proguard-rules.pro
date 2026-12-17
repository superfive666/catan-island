# Project-specific R8 rules. Defaults come from proguard-android-optimize.txt; kotlinx.serialization, OkHttp and
# AndroidX ship their own consumer rules.

# Credential Manager loads its Play Services provider reflectively (documented requirement).
-if class androidx.credentials.CredentialManager
-keep class androidx.credentials.playservices.** {
  *;
}
