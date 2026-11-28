plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
    alias(libs.plugins.metro)
}

val releaseBuild = providers.gradleProperty("releaseBuild").orNull == "true"
val releaseVersionName = providers.gradleProperty("versionName").orNull
val releaseVersionCode = providers.gradleProperty("versionCode").orNull?.toInt()
fun signingEnv(name: String): String = providers.environmentVariable(name).orNull
    ?.takeIf { it.isNotBlank() } ?: error("Missing $name for release signing")

if (releaseBuild) {
    require(releaseVersionName?.matches(Regex("[1-9][0-9]*\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)")) == true)
    require(releaseVersionCode != null && releaseVersionCode in 1..2100000000)
}

android {
    namespace = "io.github.pavelshe11.smsagent"
    compileSdk {
        version = release(36)
    }

    defaultConfig {
        applicationId = "io.github.pavelshe11.smsagent"
        minSdk = 23
        targetSdk = 36
        versionCode = releaseVersionCode ?: 1
        versionName = releaseVersionName ?: "1.0"

        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    signingConfigs {
        if (releaseBuild) {
            create("release") {
                storeFile = file(signingEnv("KEYSTORE_PATH"))
                require(storeFile!!.isFile) { "Release keystore does not exist" }
                storePassword = signingEnv("KEYSTORE_PASSWORD")
                keyAlias = signingEnv("KEY_ALIAS")
                keyPassword = signingEnv("KEY_PASSWORD")
            }
        }
    }

    buildTypes {
        release {
            if (releaseBuild) {
                signingConfig = signingConfigs.getByName("release")
            }
            isMinifyEnabled = false
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro"
            )
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_11
        targetCompatibility = JavaVersion.VERSION_11
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
    testOptions {
        unitTests.isReturnDefaultValues = true
    }
}

dependencies {
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.core.splashscreen)
    implementation(libs.androidx.lifecycle.process)
    implementation(libs.androidx.lifecycle.runtime.ktx)
    implementation(libs.androidx.activity.compose)
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.essenty.lifecycle.coroutines)
    implementation(libs.essenty.back.handler)
    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.compose.ui.graphics)
    implementation(libs.androidx.compose.ui.tooling.preview)
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.compose.material.icons.extended)
    implementation(libs.androidx.compose.animation)
    implementation(libs.decompose)
    implementation(libs.decompose.extensions.compose)
    implementation(libs.mvikotlin)
    implementation(libs.mvikotlin.main)
    implementation(libs.mvikotlin.coroutines)
    debugImplementation(libs.mvikotlin.logging)
    implementation(libs.ktor.client.logging)
    implementation(libs.slf4j.android)
    implementation(libs.datastore.preferences)
    implementation(libs.ktor.client.core)
    implementation(libs.ktor.client.okhttp)
    implementation(libs.ktor.client.content.negotiation)
    implementation(libs.ktor.serialization.kotlinx.json)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.camera.camera2)
    implementation(libs.camera.lifecycle)
    implementation(libs.camera.compose)
    implementation(libs.mlkit.barcode)
    debugImplementation(libs.androidx.compose.ui.tooling)
    debugImplementation(libs.androidx.compose.ui.test.manifest)
    androidTestImplementation(platform(libs.androidx.compose.bom))
    androidTestImplementation("androidx.compose.ui:ui-test-junit4")
    androidTestImplementation("androidx.test:runner:1.6.2")
    testImplementation("au.com.dius.pact.consumer:junit:4.6.17")
    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.coroutines.test)
    testImplementation(libs.ktor.client.mock)
    testImplementation("io.mockk:mockk:1.13.13")
}
