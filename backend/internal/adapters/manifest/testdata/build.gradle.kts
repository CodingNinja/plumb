plugins {
    kotlin("jvm") version "1.9.24"
}
// implementation("commented:out:1.0")
java { toolchain { languageVersion = JavaLanguageVersion.of(21) } }
dependencies {
    implementation("org.springframework:spring-core:6.1.5")
    testImplementation("junit:junit")
    api 'com.google.guava:guava:33.0.0-jre'
}
include(":app", ":libs:util")
