# Broker parser fixtures

The `*.json` files are broker responses shaped like the Toss documentation, with made-up values.

`golden_java.txt` holds what the Java parser returned for the same files:
- The private parse method of `TossInvestClient`.
- Called by reflection from a small JDK 21 program on the `myworld-invest` runtime classpath.

`parse_test.go` checks that the Go parser prints the same lines. The Java classes are gone, so the file cannot be made again: when the parser changes on purpose, say in the test how it differs. Do not edit the file by hand. (The lines of KIS and Kiwoom were cut off its end when their clients were removed.)
