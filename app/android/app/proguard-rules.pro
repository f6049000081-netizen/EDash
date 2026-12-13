# R8 rules for the release build. Flutter's Gradle plugin adds the engine's own rules.

# The Play Store's deferred-components classes that Flutter's engine references but this app doesn't use.
-dontwarn com.google.android.play.core.**

# Strip debug and verbose logging from release builds.
-assumenosideeffects class android.util.Log {
    public static int v(...);
    public static int d(...);
}
