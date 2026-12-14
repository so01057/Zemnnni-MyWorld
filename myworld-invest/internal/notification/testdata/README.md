# Brief format fixtures

`brief_formats_java.txt` is what the Java `MorningBriefService` number formatters (`formatPrice`, `formatKrw`) returned for the inputs in `notification_test.go`. It was made by calling them by reflection from a JDK 21 program on the `myworld-invest` runtime classpath. Regenerate it from the Java classes rather than editing it by hand.
